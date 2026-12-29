package sender

import "saundo/internal/airplay/crypto"

// homePodMini2Model is the one receiver known to accept a bare SETPEERS and
// still never complete the PTP exchange; it needs the SETPEERSX timing-peer
// dictionary form. Verified HomePod models keep the address-list form.
const homePodMini2Model = "AudioAccessory11,1"

// timingPeerList carries the stereo pair's member addresses for SETPEERS
// together with the receiver model that selects the announcement form.
type timingPeerList struct {
	hosts []string
	model string
}

// SetReceiverModel records the receiver model that selects the SETPEERS form
// on a pair session. Call before Start; an empty or unknown model keeps
// SETPEERS.
func (s *Sender) SetReceiverModel(model string) { s.timingPeers.model = model }

// sendSetPeers announces the PTP peers before the stream SETUP. The receiver
// includes itself in the list; the sender's address identifies its clock.
func (s *Sender) sendSetPeers() {
	hosts := s.timingPeers.hosts
	if len(hosts) == 0 {
		hosts = []string{s.hostIP}
	}
	seen := make(map[string]bool, len(hosts)+1)
	list := make([]string, 0, len(hosts)+1)
	for _, host := range append(append([]string(nil), hosts...), s.localIP) {
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		list = append(list, host)
	}
	method := "SETPEERS"
	var payload any
	if s.timingPeers.model == homePodMini2Model && s.ap2 != nil && s.ptpClock != nil && s.localIP != "" {
		method = "SETPEERSX"
		payload = setPeersXBody(list, s.localIP, s.ap2.sessionUUID, s.ptpClock.ClockID())
	} else {
		peers := make([]any, 0, len(list))
		for _, host := range list {
			peers = append(peers, host)
		}
		payload = peers
	}
	body, err := crypto.Encode(payload)
	if err != nil {
		s.fail("Could not build the " + method + " plist")
		return
	}
	s.pairStage = pairAP2SetPeers
	if s.ptpClock != nil {
		// SETPEERS/SETPEERSX is a no-op on a PTP session, and the receiver's
		// clock is already running. Activate the follower with the request
		// instead of waiting for the reply, so its three exchanges overlap
		// the round trip.
		s.ptpClock.Activate()
	}
	s.sendAP2RTSP(method, s.rtspURI(), "application/x-apple-binary-plist", body)
}

// setPeersXBody builds the timing-peer dictionary array a HomePod mini 2 needs
// for SETPEERSX. The sender comes first with its clock id and the SETUP
// timingPeerInfo ID; the receivers carry no ClockID.
func setPeersXBody(hosts []string, localIP, senderID string, clockID uint64) []any {
	peers := make([]any, 0, len(hosts))
	peers = append(peers, map[string]any{
		"ID":                                senderID,
		"DeviceType":                        int64(0),
		"ClockID":                           int64(clockID),
		"SupportsClockPortMatchingOverride": false,
		"Addresses":                         []any{localIP},
	})
	for _, host := range hosts {
		if host == localIP {
			continue
		}
		peers = append(peers, map[string]any{
			"ID":                                upperASCII(uuidV4Lower()),
			"DeviceType":                        int64(0),
			"SupportsClockPortMatchingOverride": false,
			"Addresses":                         []any{host},
		})
	}
	return peers
}
