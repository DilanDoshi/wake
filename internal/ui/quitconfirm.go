package ui

// The team-quit confirm, drawn as a question card (owner's 2026-12-01 ask): the
// card's frame and ⚠ lead, a question naming the team and who it stops, each
// option with its own description, and the card's key line. It stays a Picker,
// not a Card - picker.go says why - so it shares the card's drawing and none of
// its lifecycle: cardFrame, optionRow, detailBlock.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const (
	// quitConfirmTitle is the headline set into the top edge, after cardLead.
	quitConfirmTitle = "quit %s%s"

	// quitConfirmAsk names the team and who the quit stops: the prefix, then
	// each held member, then the team.
	quitConfirmAsk = "Stop %s, the live members of %s%s?"

	// What each option does, drawn under it. "for good" belongs to the quit
	// option's label alone: the live process does not come back, but the
	// conversation stays on disk (quit.go), so a description that claimed the
	// quit "cannot be resumed" would be false.
	quitNeverMindDetail = "Stop nobody; the team keeps running."
	quitEndsMany        = "Ends them now. Their conversations stay; " + resumeVerb + " can reopen one."
	quitEndsOne         = "Ends it now. Its conversation stays; " + resumeVerb + " can reopen it."

	// quitConfirmKeys is the confirm's key line: the card's move pair and esc.
	quitConfirmKeys = cardMoveKeys + cardDot + escGlyph + " cancel"
)

// quitView draws the confirm from what the Picker holds: View has no App, and the
// members are held from the open anyway. The whole card when the pane has room
// for it; otherwise the question and the two options alone, so the quit row and
// the key line stay on screen (pickerView hands the room).
func (p Picker) quitView(width int) string {
	whole := p.quitCard(width, true)
	if p.room == 0 || lipgloss.Height(whole) <= p.room {
		return whole
	}
	return p.quitCard(width, false)
}

func (p Picker) quitCard(width int, whole bool) string {
	return cardFrame(width, cardLead+fmt.Sprintf(quitConfirmTitle, agentPrefix, p.Team),
		func(inner int) string { return p.quitBody(inner, whole) },
		func(int) string { return quitConfirmKeys })
}

// quitBody is the question, then each option with its description, then who stays
// parked. The descriptions are wrapped, never cut: they are what the quit does.
func (p Picker) quitBody(inner int, whole bool) string {
	ends := quitEndsMany
	if len(p.Targets) == 1 {
		ends = quitEndsOne
	}
	details := []string{quitNeverMindDetail, ends}
	handles := agentPrefix + strings.Join(p.Names, " "+agentPrefix)
	rows := []string{questionText(fmt.Sprintf(quitConfirmAsk, handles, agentPrefix, p.Team), inner)}
	if whole {
		rows = append(rows, "")
	}
	for i, option := range p.Options {
		rows = append(rows, optionRow(option, inner, i == p.Cursor, false, AccentStyle))
		if whole {
			rows = append(rows, detailBlock(details[i], inner))
		}
	}
	if whole && len(p.Parked) > 0 {
		rows = append(rows, "", detailBlock(p.parkedLine(), inner))
	}
	return strings.Join(rows, "\n")
}

// parkedLine says the parked members stay parked, and how a /resume then a /quit
// ends them too.
func (p Picker) parkedLine() string {
	stays, them := "stays", "it"
	if len(p.Parked) > 1 {
		stays, them = "stay", "them"
	}
	return fmt.Sprintf(quitTeamParked, agentPrefix+strings.Join(p.Parked, " "+agentPrefix), stays,
		agentPrefix, p.Team, agentPrefix, p.Team, them)
}
