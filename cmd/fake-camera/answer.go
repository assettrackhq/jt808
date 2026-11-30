// ABOUTME: A terminal answering its platform, so the downlink half of the gateway can be tried.
// ABOUTME: Which answer a command gets is the protocol's decision: a card query comes back as a listing.
package main

import (
	"log"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/terminal"
)

// answer replies to what the platform asked. Returning false leaves the general
// acknowledgement to the terminal loop, which is what a camera does for most commands.
func answer(c *terminal.Client, msg *jt808.Message) bool {
	log.Printf("platform asked for %s", msg.Header.ID)
	switch msg.Header.ID {
	case jt808.MsgLiveVideo:
		var p jt808.LiveVideo
		if err := p.Decode(msg.Body); err != nil {
			log.Printf("live request: %v", err)
			return false
		}
		startLive(sim, p)
		return false
	case jt808.MsgFTPUpload:
		return fromCard(c, msg)
	case jt808.MsgLiveControl:
		var p jt808.LiveControl
		if err := p.Decode(msg.Body); err == nil && p.Command == jt808.CloseStream {
			stopLive(p.Channel)
		}
		return false
	}
	if msg.Header.ID != jt808.MsgQueryResources {
		return false
	}
	// A camera echoes the serial it was asked on; a listing that does not is one no
	// platform can pair with its question.
	if _, err := c.Send(jt808.MsgResourceList, resourceList(msg.Header.Serial)); err != nil {
		log.Printf("resource list: %v", err)
	}
	return true
}
