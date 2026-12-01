package notify

import (
	"fmt"
	"io"

	"github.com/gen2brain/beeep"

	"github.com/micutio/airspottr/assets"
	obs "github.com/micutio/airspottr/internal/domain/observation"
)

// BeeepNotifier emits desktop notifications for rare sighting events.
type BeeepNotifier struct {
	out io.Writer
}

func NewBeeepNotifier(appName string, consoleOut io.Writer) *BeeepNotifier {
	beeep.AppName = appName //nolint:reassign // This is the only way to set app name in beeep.
	if consoleOut == nil {
		consoleOut = io.Discard
	}
	return &BeeepNotifier{
		out: consoleOut,
	}
}

func DefaultRarityNotifyToggles() obs.RarityNotifyToggles {
	return obs.RarityNotifyToggles{Type: true, Operator: true, Country: true}
}

func (n *BeeepNotifier) EmitRarityNotifications(
	sightings []obs.AircraftSighting,
	toggles obs.RarityNotifyToggles,
) {
	for i := range sightings {
		if sightings[i].Rarities == obs.NoRarity {
			continue
		}
		n.emitRarityWithToggles(sightings[i], toggles)
	}
}

func (n *BeeepNotifier) DefaultRarityNotifyToggles() obs.RarityNotifyToggles {
	return DefaultRarityNotifyToggles()
}

func (n *BeeepNotifier) emitRarityWithToggles(
	sighting obs.AircraftSighting,
	toggles obs.RarityNotifyToggles,
) {
	rarityFlag := enabledRarityFlags(sighting.Rarities, toggles)
	if rarityFlag == obs.NoRarity {
		return
	}

	msg := formatRareSighting(sighting, rarityFlag)
	_, _ = fmt.Fprintf(n.out, "%s\n%s\n", msg.header, msg.body)
	if err := beeep.Notify(msg.header, msg.body, assets.IconPNG); err != nil {
		_, _ = fmt.Fprintf(n.out, "warning: desktop notification failed: %v\n", err)
	}
}

func enabledRarityFlags(rarities obs.RarityFlag, toggles obs.RarityNotifyToggles) obs.RarityFlag {
	var flag obs.RarityFlag
	if toggles.Type && rarities&obs.RareType != 0 {
		flag |= obs.RareType
	}
	if toggles.Operator && rarities&obs.RareOperator != 0 {
		flag |= obs.RareOperator
	}
	if toggles.Country && rarities&obs.RareCountry != 0 {
		flag |= obs.RareCountry
	}
	return flag
}

type notifyMsg struct {
	header string
	body   string
}

// formatRareSighting creates notification content from the given sighting
// and rarity information.
func formatRareSighting(
	sighting obs.AircraftSighting,
	rarityFlag obs.RarityFlag,
) notifyMsg {
	typeTag := sighting.TypeDesc
	if sighting.TypeShort != "" {
		typeTag = sighting.TypeShort
	}
	regAndCallsign := fmt.Sprintf("Reg %s, Callsign %s", sighting.LastFlightNo, sighting.Registration)
	distAndDirection := fmt.Sprintf("%3.0f %s", sighting.Distance, sighting.Direction)

	switch rarityFlag { //nolint:exhaustive // NoRarity is filtered before calling formatRareSighting.
	case obs.RareType:
		return notifyMsg{
			header: fmt.Sprintf("Rare Type: %s", typeTag),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareOperator:
		return notifyMsg{
			header: fmt.Sprintf("Rare Operator: %s", sighting.Operator),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareCountry:
		return notifyMsg{
			header: fmt.Sprintf("Rare Country: %s", sighting.Country),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareType | obs.RareOperator:
		return notifyMsg{
			header: fmt.Sprintf("Rare Type & Operator: %s", typeTag),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Operator,
				regAndCallsign,
				distAndDirection),
		}
	case obs.RareType | obs.RareCountry:
		return notifyMsg{
			header: fmt.Sprintf("Rare Type & Country: %s", typeTag),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Country,
				regAndCallsign,
				distAndDirection),
		}
	case obs.RareOperator | obs.RareCountry:
		return notifyMsg{
			header: fmt.Sprintf("Rare Country & Operator: %s", sighting.Country),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Operator,
				regAndCallsign,
				distAndDirection),
		}
	case obs.RareType | obs.RareOperator | obs.RareCountry:
		return notifyMsg{
			header: fmt.Sprintf("TRIFECTA: %s, %s", typeTag, sighting.Country),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Operator,
				regAndCallsign,
				distAndDirection),
		}
	default:
		panic("unknown rare type")
	}
}
