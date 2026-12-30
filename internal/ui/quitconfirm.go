package ui

// The team-quit confirm, drawn as a question card (owner's 2026-12-01 ask): the
// card's frame and ⚠ lead, a question naming the team and who it stops, the two
// options, the cursored one's description in one slot under them (owner's
// 2026-12-03 pick), and the card's key line. It stays a Picker, not a Card -
// picker.go says why - so it shares the card's drawing and none of its
// lifecycle: cardFrame, optionRow, detailBlock.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	// quitConfirmTitle is the headline set into the top edge, after cardLead.
	quitConfirmTitle = "quit %s%s"

	// The question: who the quit stops, named (the prefix, then each held member,
	// then the team) or, when the pane cannot hold the names, counted.
	quitConfirmAsk      = "Stop %s, the live %s of %s%s?"
	quitConfirmCountAsk = "Stop %s of %s%s?"

	// What each option does, drawn when the cursor is on it. "for good" belongs to the quit
	// option's label alone: the live process does not come back, but the
	// conversation stays on disk (quit.go), so a description that claimed the
	// quit "cannot be resumed" would be false.
	quitNeverMindDetail = "Stop nobody; nothing changes."
	quitEndsMany        = "Ends them now. Their conversations stay; " + resumeVerb + " can reopen one."
	quitEndsOne         = "Ends it now. Its conversation stays; " + resumeVerb + " can reopen it."

	// quitCloudStays is said under the card of a team with cloud members.
	quitCloudStays     = "%s runs on Claude's cloud: quitting drops its row here and the session keeps running, using your plan, until you stop it in the Claude app."
	quitCloudStaysMany = "%s run on Claude's cloud: quitting drops their rows here and the sessions keep running, using your plan, until you stop them in the Claude app."

	// quitCloudAsk ends the question where the pane has no room for the note under it.
	quitCloudAsk = " %s %s running."

	// What the quit does when members run on Claude's cloud: a stop drops their rows and leaves the sessions,
	// and there is no conversation on disk here for /resume to reopen.
	quitEndsAllCloudOne  = "Drops its row. Its cloud session keeps running."
	quitEndsAllCloudMany = "Drops their rows. Their cloud sessions keep running."
	quitEndsSomeCloud    = "Ends the local ones now; their conversations stay, and " + resumeVerb + " can reopen one. The cloud ones only lose their rows."

	// quitConfirmKeys is the confirm's key line: the card's move pair and esc.
	quitConfirmKeys = cardMoveKeys + cardDot + escGlyph + " cancel"
)

// The card's three forms, fullest first: everything; the question and the two
// options, the description slot and the parked line gone; the same with the
// members counted, not named.
const (
	quitWhole = iota
	quitShort
	quitCount
)

// quitView draws the confirm from what the Picker holds: View has no App, and the
// members are held from the open anyway. The fullest form the pane has room for,
// so the quit row and the key line stay on screen (pickerView hands the room).
func (p Picker) quitView(width int) string {
	var card string
	for tier := quitWhole; tier <= quitCount; tier++ {
		if card = p.quitCard(width, tier); p.room == 0 || lipgloss.Height(card) <= p.room {
			break
		}
	}
	return card
}

// quitCard is the confirm at one tier. Its key line drops esc whole when the room
// the card hands it is too short, as the card's own does.
func (p Picker) quitCard(width, tier int) string {
	return cardFrame(width, cardLead+fmt.Sprintf(quitConfirmTitle, agentPrefix, p.Team),
		func(inner int) string { return p.quitBody(inner, tier) },
		func(room int) string {
			if ansi.StringWidth(quitConfirmKeys) <= room {
				return quitConfirmKeys
			}
			return cardMoveKeys
		})
}

// quitBody is the question, the two options, the cursored option's description,
// then who stays parked. The words are wrapped, never cut: they are what the quit does.
func (p Picker) quitBody(inner, tier int) string {
	n := len(p.Targets)
	ask := fmt.Sprintf(quitConfirmCountAsk, plural(n, "live agent"), agentPrefix, p.Team)
	if tier != quitCount {
		members := "members"
		if n == 1 {
			members = "member"
		}
		ask = fmt.Sprintf(quitConfirmAsk, agentPrefix+strings.Join(p.Names, " "+agentPrefix), members, agentPrefix, p.Team)
	}
	ends := quitEnds(n, len(p.Cloud))
	whole := tier == quitWhole
	if !whole && len(p.Cloud) > 0 { // the short forms drop the note, so the question says it
		verb := "keep"
		if len(p.Cloud) == 1 {
			verb = "keeps"
		}
		ask += fmt.Sprintf(quitCloudAsk, plural(len(p.Cloud), "cloud agent"), verb)
	}
	rows := []string{questionText(ask, inner)}
	if whole {
		rows = append(rows, "")
	}
	for i, option := range p.Options {
		rows = append(rows, optionRow(option, inner, i == p.Cursor, false, AccentStyle))
	}
	if whole {
		rows = append(rows, "", quitSlot([]string{quitNeverMindDetail, ends}, p.Cursor, inner))
	}
	if whole && len(p.Cloud) > 0 {
		rows = append(rows, "", detailBlock(quitCloudNote(p.Cloud), inner))
	}
	if whole && len(p.Parked) > 0 {
		stays, them := "stays", "it"
		if len(p.Parked) > 1 {
			stays, them = "stay", "them"
		}
		parked := fmt.Sprintf(quitTeamParked, agentPrefix+strings.Join(p.Parked, " "+agentPrefix), stays,
			agentPrefix, p.Team, agentPrefix, p.Team, them)
		rows = append(rows, "", detailBlock(parked, inner))
	}
	return strings.Join(rows, "\n")
}

// quitEnds is what the quit option does, for n members of which cloud run on Claude's cloud.
func quitEnds(n, cloud int) string {
	switch {
	case cloud == 0 && n == 1:
		return quitEndsOne
	case cloud == 0:
		return quitEndsMany
	case cloud == n && n == 1:
		return quitEndsAllCloudOne
	case cloud == n:
		return quitEndsAllCloudMany
	}
	return quitEndsSomeCloud
}

// quitCloudNote is what a quit leaves alone: the cloud members' sessions, which go
// on running and using the plan, with only their rows dropped here.
func quitCloudNote(names []string) string {
	form := quitCloudStays
	if len(names) > 1 {
		form = quitCloudStaysMany
	}
	return fmt.Sprintf(form, agentPrefix+strings.Join(names, " "+agentPrefix))
}

// quitSlot is the cursored option's description, drawn as the card's own detail
// slot (detailBlock: wrapped, never cut, under the options) held to the height of
// the tallest description, so a ↓ changes its words and moves nothing else. The
// rows that make up the difference are detailBlock's empty slot, not blank ones:
// cardFrame trims a body's trailing blank rows.
func quitSlot(details []string, cursor, inner int) string {
	blocks := make([]string, len(details))
	tallest := 0
	for i, detail := range details {
		blocks[i] = detailBlock(detail, inner)
		tallest = max(tallest, lipgloss.Height(blocks[i]))
	}
	rows := strings.Split(blocks[cursor], "\n")
	for len(rows) < tallest {
		rows = append(rows, detailBlock("", inner))
	}
	return strings.Join(rows, "\n")
}
