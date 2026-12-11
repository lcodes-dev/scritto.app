package core

import "testing"

func TestAskingOneAccountForNewMailLeavesTheOthersAlone(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.CheckForNewMailIn("first")
	expectEqual(t, scritto.newMailRequestsOf("first"), uint32(1))
	expectEqual(t, scritto.newMailRequestsOf("second"), uint32(0))
	must[struct{}](t)(struct{}{}, scritto.CheckForNewMail())
	expectEqual(t, scritto.newMailRequestsOf("second"), uint32(1))
}
