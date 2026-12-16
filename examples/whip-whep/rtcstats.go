// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

//go:build !js

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/pion/webrtc/v5"
)

// clientInfo is the client-level create entry, as rtcstats-js writes for browsers.
//
//nolint:gochecknoglobals
var clientInfo = map[string]any{
	"userAgentData": map[string]any{
		"brands": []map[string]string{{"brand": "pion", "version": "5.0"}},
	},
}

// rtcStatsDump is an rtcstats dump file (uncompressed) for a single PeerConnection.
type rtcStatsDump struct {
	mu       sync.Mutex
	file     *os.File
	lastTime int64
}

func newRTCStatsDump(path string) (*rtcStatsDump, error) {
	file, err := os.Create(path) //nolint:gosec
	if err != nil {
		return nil, err
	}
	if _, err = file.WriteString("RTCStatsDump\n{\"fileFormat\":3}\n"); err != nil {
		return nil, err
	}

	dump := &rtcStatsDump{file: file}
	dump.writeLine([]any{"create", nil, clientInfo})

	return dump, nil
}

func (d *rtcStatsDump) write(pcID, method string, value any, extra ...any) {
	d.writeLine(append([]any{method, pcID, value}, extra...))
}

func (d *rtcStatsDump) writeLine(line []any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file == nil {
		return
	}
	now := time.Now().UnixMilli()
	line = append(line, now-d.lastTime)
	d.lastTime = now

	b, err := json.Marshal(line)
	if err != nil {
		fmt.Printf("rtcstats: failed to serialize %v: %v\n", line[0], err)

		return
	}
	_, _ = d.file.Write(append(b, '\n'))
}

func (d *rtcStatsDump) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file != nil {
		_ = d.file.Close()
		d.file = nil
	}
}

// newRTCStatsTracer writes the trace of a single PeerConnection to path.
func newRTCStatsTracer(path string, statsInterval time.Duration) (*rtcStatsTracer, error) {
	dump, err := newRTCStatsDump(path)
	if err != nil {
		return nil, err
	}

	return &rtcStatsTracer{
		dump:          dump,
		pcID:          "PC_0",
		counters:      map[string]int{},
		pending:       map[string]string{},
		statsInterval: statsInterval,
		done:          make(chan struct{}),
	}, nil
}

// rtcStatsTracer traces a single PeerConnection into an rtcStatsDump.
type rtcStatsTracer struct {
	mu       sync.Mutex
	dump     *rtcStatsDump
	pcID     string
	counters map[string]int
	pending  map[string]string // last trackingId per method, for OnSuccess/OnFailure.
	implicit bool              // last SetLocalDescription had no SDP.

	pc            *webrtc.PeerConnection
	statsInterval time.Duration
	statsOnce     sync.Once
	done          chan struct{}
}

// setPeerConnection enables getStats polling once connected.
func (r *rtcStatsTracer) setPeerConnection(pc *webrtc.PeerConnection) {
	r.mu.Lock()
	r.pc = pc
	r.mu.Unlock()
}

func (r *rtcStatsTracer) trace(method string, value any, extra ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.traceLocked(method, value, extra...)
}

func (r *rtcStatsTracer) traceLocked(method string, value any, extra ...any) {
	r.dump.write(r.pcID, method, value, extra...)
}

// traceStart traces an operation and remembers its tracking id.
func (r *rtcStatsTracer) traceStart(method string, value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	trackingID := fmt.Sprintf("%s-%d", method, r.counters[method])
	r.counters[method]++
	r.pending[method] = trackingID
	r.traceLocked(method, value, trackingID)
}

func (r *rtcStatsTracer) traceResult(method, suffix string, value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.traceLocked(method+suffix, value, r.pending[method])
}

func (r *rtcStatsTracer) startStats(reason string) {
	r.statsOnce.Do(func() {
		go func() {
			r.getStats(reason)
			ticker := time.NewTicker(r.statsInterval)
			defer ticker.Stop()
			for {
				select {
				case <-r.done:
					return
				case <-ticker.C:
					r.getStats("")
				}
			}
		}()
	})
}

func (r *rtcStatsTracer) getStats(reason string) {
	r.mu.Lock()
	pc := r.pc
	r.mu.Unlock()
	if pc == nil {
		return
	}
	stats := pc.GetStats()
	if reason != "" {
		r.trace("getStats", stats, reason)
	} else {
		r.trace("getStats", stats)
	}
}

func sanitizeConfiguration(configuration webrtc.Configuration) webrtc.Configuration {
	configuration.ICEServers = append([]webrtc.ICEServer(nil), configuration.ICEServers...)
	for i := range configuration.ICEServers {
		configuration.ICEServers[i].Credential = nil
	}
	configuration.Certificates = nil

	return configuration
}

func dataChannelOptions(channel *webrtc.DataChannel) []any {
	return []any{channel.Label(), map[string]any{
		"ordered":           channel.Ordered(),
		"maxPacketLifeTime": channel.MaxPacketLifeTime(),
		"maxRetransmits":    channel.MaxRetransmits(),
		"protocol":          channel.Protocol(),
		"negotiated":        channel.Negotiated(),
		"id":                channel.ID(),
	}}
}

func (r *rtcStatsTracer) OnCreate(configuration webrtc.Configuration) {
	r.trace("create", sanitizeConfiguration(configuration))
}

func (r *rtcStatsTracer) OnCreateOffer(options *webrtc.OfferOptions) {
	r.traceStart("createOffer", options)
}

func (r *rtcStatsTracer) OnCreateOfferSuccess(description *webrtc.SessionDescription) {
	r.traceResult("createOffer", "OnSuccess", description)
}

func (r *rtcStatsTracer) OnCreateOfferFailure(err error) {
	r.traceResult("createOffer", "OnFailure", err.Error())
}

func (r *rtcStatsTracer) OnCreateAnswer(options *webrtc.AnswerOptions) {
	r.traceStart("createAnswer", options)
}

func (r *rtcStatsTracer) OnCreateAnswerSuccess(description *webrtc.SessionDescription) {
	r.traceResult("createAnswer", "OnSuccess", description)
}

func (r *rtcStatsTracer) OnCreateAnswerFailure(err error) {
	r.traceResult("createAnswer", "OnFailure", err.Error())
}

func (r *rtcStatsTracer) OnSetLocalDescription(description *webrtc.SessionDescription) {
	r.mu.Lock()
	r.implicit = description.SDP == ""
	r.mu.Unlock()
	if description.SDP == "" {
		r.traceStart("setLocalDescription", nil)
	} else {
		r.traceStart("setLocalDescription", description)
	}
}

func (r *rtcStatsTracer) OnSetLocalDescriptionSuccess(description *webrtc.SessionDescription) {
	r.mu.Lock()
	implicit := r.implicit
	r.mu.Unlock()
	if implicit {
		r.traceResult("setLocalDescription", "OnSuccess", description)
	} else {
		r.traceResult("setLocalDescription", "OnSuccess", nil)
	}
}

func (r *rtcStatsTracer) OnSetLocalDescriptionFailure(err error) {
	r.traceResult("setLocalDescription", "OnFailure", err.Error())
}

func (r *rtcStatsTracer) OnSetRemoteDescription(description *webrtc.SessionDescription) {
	r.traceStart("setRemoteDescription", description)
}

func (r *rtcStatsTracer) OnSetRemoteDescriptionSuccess() {
	r.traceResult("setRemoteDescription", "OnSuccess", nil)
}

func (r *rtcStatsTracer) OnSetRemoteDescriptionFailure(err error) {
	r.traceResult("setRemoteDescription", "OnFailure", err.Error())
}

func (r *rtcStatsTracer) OnSetConfiguration(configuration webrtc.Configuration) {
	r.trace("setConfiguration", sanitizeConfiguration(configuration))
}

func (r *rtcStatsTracer) OnClose() {
	r.trace("close", nil)
	r.mu.Lock()
	defer r.mu.Unlock()
	close(r.done)
	r.dump.close()
}

func (r *rtcStatsTracer) OnICECandidate(candidate *webrtc.ICECandidate) {
	if candidate == nil {
		r.trace("onicecandidate", nil)

		return
	}
	r.trace("onicecandidate", candidate.ToJSON())
}

func (r *rtcStatsTracer) OnAddICECandidate(candidate webrtc.ICECandidateInit) {
	r.traceStart("addIceCandidate", candidate)
}

func (r *rtcStatsTracer) OnAddICECandidateSuccess() {
	r.traceResult("addIceCandidate", "OnSuccess", nil)
}

func (r *rtcStatsTracer) OnAddICECandidateFailure(err error) {
	r.traceResult("addIceCandidate", "OnFailure", err.Error())
}

func (r *rtcStatsTracer) OnCreateDataChannel(channel *webrtc.DataChannel) {
	r.trace("createDataChannel", dataChannelOptions(channel))
}

func (r *rtcStatsTracer) OnDataChannel(channel *webrtc.DataChannel) {
	r.trace("ondatachannel", []any{channel.ID(), channel.Label()})
}

func (r *rtcStatsTracer) OnAddTransceiver(
	kind webrtc.RTPCodecType, track webrtc.TrackLocal, init *webrtc.RTPTransceiverInit,
) {
	args := []any{kind.String()}
	if track != nil {
		args[0] = []any{track.Kind().String(), track.ID(), "", track.StreamID()}
	}
	if init != nil {
		args = append(args, map[string]any{"direction": init.Direction.String()})
	}
	r.trace("addTransceiver", args)
}

func (r *rtcStatsTracer) OnAddTrack(track webrtc.TrackLocal) {
	r.trace("addTrack", []any{track.Kind().String(), track.ID(), "", track.StreamID()})
}

func (r *rtcStatsTracer) OnTrack(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
	r.trace("ontrack", []any{track.Kind().String(), track.ID(), "", track.StreamID()})
}

func (r *rtcStatsTracer) OnSignalingStateChange(state webrtc.SignalingState) {
	r.trace("onsignalingstatechange", state.String())
}

func (r *rtcStatsTracer) OnICEConnectionStateChange(state webrtc.ICEConnectionState) {
	r.trace("oniceconnectionstatechange", state.String())
}

func (r *rtcStatsTracer) OnConnectionStateChange(state webrtc.PeerConnectionState) {
	r.trace("onconnectionstatechange", state.String())
	if state == webrtc.PeerConnectionStateConnected || state == webrtc.PeerConnectionStateFailed {
		r.startStats(state.String() + "-0")
	}
}

func (r *rtcStatsTracer) OnICEGatheringStateChange(state webrtc.ICEGatheringState) {
	r.trace("onicegatheringstatechange", state.String())
}

func (r *rtcStatsTracer) OnNegotiationNeeded() { r.trace("onnegotiationneeded", nil) }
