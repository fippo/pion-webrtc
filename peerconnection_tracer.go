// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

//go:build !js

package webrtc

// PeerConnectionTracer is a passive observer of PeerConnection API calls
// and events, intended for diagnostics such as rtcstats or webrtc-internals
// style dumps. It mirrors libWebRTC's PeerConnectionTracerInterface.
//
// Methods may be called concurrently from different goroutines and must
// not block. Implementations must not call back into the PeerConnection
// from within a method. Arguments must not be retained or modified past
// the call; serialize what is needed instead.
type PeerConnectionTracer interface {
	// OnCreate is the first event, with the configuration as the application supplied it.
	OnCreate(configuration Configuration)

	OnCreateOffer(options *OfferOptions)
	OnCreateOfferSuccess(description *SessionDescription)
	OnCreateOfferFailure(err error)

	OnCreateAnswer(options *AnswerOptions)
	OnCreateAnswerSuccess(description *SessionDescription)
	OnCreateAnswerFailure(err error)

	// OnSetLocalDescription has an empty SDP when the application relies on the
	// last created offer or answer. Success carries the applied description.
	OnSetLocalDescription(description *SessionDescription)
	OnSetLocalDescriptionSuccess(description *SessionDescription)
	OnSetLocalDescriptionFailure(err error)

	OnSetRemoteDescription(description *SessionDescription)
	OnSetRemoteDescriptionSuccess()
	OnSetRemoteDescriptionFailure(err error)

	// OnSetConfiguration is called when SetConfiguration succeeded.
	OnSetConfiguration(configuration Configuration)

	OnClose()

	// OnICECandidate mirrors OnICECandidate, nil signals the end of gathering.
	OnICECandidate(candidate *ICECandidate)

	OnAddICECandidate(candidate ICECandidateInit)
	OnAddICECandidateSuccess()
	OnAddICECandidateFailure(err error)

	// OnCreateDataChannel is called when CreateDataChannel succeeded.
	OnCreateDataChannel(channel *DataChannel)
	// OnDataChannel is called for data channels opened by the remote peer.
	OnDataChannel(channel *DataChannel)

	// OnAddTransceiver is called when AddTransceiverFromKind or AddTransceiverFromTrack
	// succeeded. track is nil for the former, init is nil if none was passed.
	OnAddTransceiver(kind RTPCodecType, track TrackLocal, init *RTPTransceiverInit)
	// OnAddTrack is called when AddTrack succeeded.
	OnAddTrack(track TrackLocal)
	// OnTrack mirrors OnTrack.
	OnTrack(track *TrackRemote, receiver *RTPReceiver)

	OnSignalingStateChange(state SignalingState)
	OnICEConnectionStateChange(state ICEConnectionState)
	OnConnectionStateChange(state PeerConnectionState)
	OnICEGatheringStateChange(state ICEGatheringState)
	OnNegotiationNeeded()
}

// NewPeerConnectionWithTracer is like NewPeerConnection but attaches tracer
// to the PeerConnection for its whole lifetime.
func (api *API) NewPeerConnectionWithTracer(
	configuration Configuration,
	tracer PeerConnectionTracer,
) (*PeerConnection, error) {
	return api.newPeerConnection(configuration, tracer)
}
