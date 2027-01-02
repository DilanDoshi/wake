package ui

// The commands a cloud agent adds: `/app` opens it in the Claude app, `/home`
// brings it home as a local agent and `/cloud` shows and sets the machine's cloud
// settings. A cloud agent is an ordinary roster row, so the target rules are
// `/status`'s (a conversation's agent, the roster's pick in main chat, `@who`,
// `@who /cmd`); a local agent and a team are refused with a sentence.
//
// None of them touches an agent's process or an address's content: /app hands the
// address the report carries to the machine's opener and never fetches it, and the
// other two write one frame the daemon answers.

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	appUsage      = appVerb + " opens the cloud agent you are in, or " + appVerb + " " + agentPrefix + "<who> opens that one"
	appNoTarget   = "which cloud agent? Open its conversation, or " + agentPrefix + "<who> " + appVerb + " from main chat"
	homeUsage     = homeVerb + " brings the cloud agent you are in home, or " + homeVerb + " " + agentPrefix + "<who> brings that one"
	homeNoTarget  = "which cloud agent? Open its conversation, or " + agentPrefix + "<who> " + homeVerb + " from main chat"
	notCloudAgent = "%s%s is a local agent; %s is for a cloud agent (start one with " + newVerb + " <name> --cloud)"

	appNoAddress = "%s%s has no address in the Claude app yet; it appears once the daemon has listed the session"
	appOpening   = "opening %s%s in the Claude app"
	appFailed    = "could not open %s%s in the Claude app: %v"

	homeAsked  = "bringing %s%s home: its conversation is copied down and resumed here as a local agent; the cloud session keeps running"
	homeFailed = "bringing a cloud agent home"

	cloudUsage = cloudVerb + " shows the settings; " + cloudVerb + " instructions <path>|" + cloudNone + " [--team <team>] sets the file whose text opens every cloud agent's first message; " +
		cloudVerb + " save <dir>|" + cloudOff + " sets where conversations are copied"
	cloudConfigFailed = "changing a cloud setting"
	teamFlag          = "--team"
)

// cloudAppAddress is where the Claude app shows a session, before its id: the host and path
// core.CloudIDFromLink reads (a test holds the two to each other).
const cloudAppAddress = "https://claude.ai/code/"

// appOpen opens a cloud session's address. A var so a test can stand in for the browser.
var appOpen = openCloudApp

// cloudTarget is the cloud agent a command is about, or a refusal said as a notice.
func (a App) cloudTarget(arg, usage, noTarget, verb string) (Agent, bool) {
	agent, ok := a.commandTarget(arg, usage, noTarget)
	if !ok {
		return Agent{}, false
	}
	if !agent.IsCloud() {
		notice.Report(notCloudAgent, agentPrefix, agent.Name, verb)
		return Agent{}, false
	}
	return agent, true
}

// openApp is `/app [@who]`.
func (a App) openApp(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	agent, ok := a.cloudTarget(arg, appUsage, appNoTarget, appVerb)
	if !ok {
		return a, nil
	}
	id, ok := core.CloudIDFromLink(agent.cloud.url)
	if !ok {
		notice.Report(appNoAddress, agentPrefix, agent.Name)
		return a, nil
	}
	notice.Report(appOpening, agentPrefix, agent.Name)
	// The address is rebuilt from the id the report's one was read for, never handed on as the
	// daemon wrote it: what the opener gets is Wake's own spelling of a Claude app address.
	name, url := agent.Name, cloudAppAddress+id
	return a, func() tea.Msg {
		if err := appOpen(url); err != nil {
			notice.Report(appFailed, agentPrefix, name, err)
		}
		return nil
	}
}

// cloudHome is `/home [@who]`.
func (a App) cloudHome(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	agent, ok := a.cloudTarget(arg, homeUsage, homeNoTarget, homeVerb)
	if !ok {
		return a, nil
	}
	notice.Report(homeAsked, agentPrefix, agent.Name)
	return a, a.write(homeFailed, rpc.Frame{Kind: rpc.FrameCloudHome, SessionID: agent.ID})
}

// cloudSettings is `/cloud`: bare shows what the report carries, and `instructions`
// and `save` write one setting.
func (a App) cloudSettings(arg string) (App, tea.Cmd) {
	fields := strings.Fields(arg)
	if len(fields) == 0 {
		notice.Report("%s", cloudSettingsText(a.daemon.cloud))
		return a.clearDraft(), nil
	}
	setting, err := parseCloudSetting(fields)
	if err != nil {
		notice.Report("%s", err.Error())
		return a, nil
	}
	notice.Report("%s", cloudSettingAsked(setting))
	return a.clearDraft(), a.write(cloudConfigFailed, rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &setting})
}

// parseCloudSetting reads `instructions <path>|none [--team <team>]` and `save <dir>|off`
// into the frame's words, fencing each.
func parseCloudSetting(fields []string) (rpc.CloudFrame, error) {
	switch strings.ToLower(fields[0]) {
	case rpc.CloudSettingInstructions:
		return parseCloudInstructions(fields[1:])
	case "save":
		return parseCloudSave(fields[1:])
	}
	return rpc.CloudFrame{}, errors.New(cloudUsage)
}

func parseCloudInstructions(words []string) (rpc.CloudFrame, error) {
	out := rpc.CloudFrame{Setting: rpc.CloudSettingInstructions}
	for i, w := range words {
		if !strings.EqualFold(w, teamFlag) {
			continue
		}
		if len(words) != i+2 {
			return out, fmt.Errorf("%s needs exactly one team name, last: %s", teamFlag, cloudUsage)
		}
		team, err := rpc.NormalizeTeam(words[i+1])
		if err != nil || team == "" {
			return out, fmt.Errorf("%s needs a team name: %q is not one", teamFlag, words[i+1])
		}
		out.Team, words = team, words[:i]
		break
	}
	path := strings.Join(words, " ")
	if len(words) == 0 {
		return out, fmt.Errorf("instructions needs a path or %q: %s", cloudNone, cloudUsage)
	}
	if strings.EqualFold(path, cloudNone) {
		return out, nil
	}
	value, err := ValidCloudPath("the instructions file", path)
	out.Value = value
	return out, err
}

func parseCloudSave(words []string) (rpc.CloudFrame, error) {
	out := rpc.CloudFrame{Setting: rpc.CloudSettingSaveDir}
	path := strings.Join(words, " ")
	if len(words) == 0 {
		return out, fmt.Errorf("save needs a directory or %q: %s", cloudOff, cloudUsage)
	}
	if strings.EqualFold(path, cloudOff) {
		return out, nil
	}
	value, err := ValidCloudPath("the save directory", path)
	out.Value = value
	return out, err
}

// cloudSettingAsked is what the keypress says, before the report shows the change.
func cloudSettingAsked(c rpc.CloudFrame) string {
	switch {
	case c.Setting == rpc.CloudSettingSaveDir && c.Value == "":
		return "turning off saving cloud conversations"
	case c.Setting == rpc.CloudSettingSaveDir:
		return "saving cloud conversations to " + c.Value
	case c.Value == "" && c.Team != "":
		return fmt.Sprintf("cloud agents on %s%s use the default instructions", agentPrefix, c.Team)
	case c.Value == "":
		return "cloud agents start with no instructions"
	case c.Team != "":
		return fmt.Sprintf("cloud agents on %s%s start with the instructions in %s", agentPrefix, c.Team, c.Value)
	}
	return "cloud agents start with the instructions in " + c.Value
}

// cloudSettingsText is bare `/cloud`: one line per setting, and the teams that
// override the default, in name order.
func cloudSettingsText(s *rpc.CloudSettings) string {
	if s == nil {
		s = &rpc.CloudSettings{}
	}
	lines := []string{"instructions: " + orWords(s.Instructions, "no instructions file")}
	teams := make([]string, 0, len(s.Teams))
	for team := range s.Teams {
		teams = append(teams, team)
	}
	sort.Strings(teams)
	for _, team := range teams {
		lines = append(lines, fmt.Sprintf("instructions for %s%s: %s", agentPrefix, team, s.Teams[team]))
	}
	lines = append(lines, "saved to: "+orWords(s.SaveDir, "not saved"))
	return strings.Join(lines, "\n")
}

func orWords(value, none string) string {
	if value == "" {
		return none
	}
	return value
}
