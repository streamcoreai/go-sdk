package streamcoreai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// TestDisconnectWhileStateChanges hangs up real connections. Closing one
// reports its state from another goroutine, which reads the peer connection
// while Disconnect clears it. Run with -race.
func TestDisconnectWhileStateChanges(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			return
		}
		offer, _ := io.ReadAll(r.Body)
		pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
		if err != nil {
			t.Error(err)
			return
		}
		t.Cleanup(func() { pc.Close() })
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: string(offer)}); err != nil {
			t.Error(err)
			return
		}
		answer, err := pc.CreateAnswer(nil)
		if err != nil {
			t.Error(err)
			return
		}
		gathered := webrtc.GatheringCompletePromise(pc)
		if err := pc.SetLocalDescription(answer); err != nil {
			t.Error(err)
			return
		}
		<-gathered
		w.Header().Set("Location", "/whip/test")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, pc.LocalDescription().SDP)
	}))
	defer srv.Close()

	for i := 0; i < 5; i++ {
		connected := make(chan struct{}, 1)
		c := NewClient(Config{
			WHIPEndpoint: srv.URL + "/whip",
			ICEServers:   []webrtc.ICEServer{{}}, // no STUN: the peer is local
		}, EventHandler{OnStatusChange: func(s ConnectionStatus) {
			if s == StatusConnected {
				select {
				case connected <- struct{}{}:
				default:
				}
			}
		}})
		if err := c.Connect(context.Background()); err != nil {
			t.Fatal(err)
		}
		select {
		case <-connected:
		case <-time.After(10 * time.Second):
			t.Fatal("not connected")
		}
		c.Disconnect()
	}
}
