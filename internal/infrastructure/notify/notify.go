package notify

import (
	"fmt"
	"io"
	"sync"

	"github.com/gen2brain/beeep"

	"github.com/micutio/airspottr/assets"
	obs "github.com/micutio/airspottr/internal/domain/observation"
)

var beeepAppNameMu sync.Mutex //nolint:gochecknoglobals // guards package-global beeep.AppName

// DispatchFunc dispatches a desktop notification.
type DispatchFunc func(title, message string, appIcon any) error

// BeeepNotifier emits desktop notifications for rare sighting events.
type BeeepNotifier struct {
	out      io.Writer
	notifyFn DispatchFunc
}

func NewBeeepNotifier(appName string, consoleOut io.Writer) *BeeepNotifier {
	beeepAppNameMu.Lock()
	beeep.AppName = appName //nolint:reassign // This is the only way to set app name in beeep.
	beeepAppNameMu.Unlock()
	return NewBeeepNotifierWithFunc(consoleOut, beeep.Notify)
}

// NewBeeepNotifierWithFunc constructs a BeeepNotifier with a custom notification dispatch function.
func NewBeeepNotifierWithFunc(consoleOut io.Writer, notifyFn DispatchFunc) *BeeepNotifier {
	if consoleOut == nil {
		consoleOut = io.Discard
	}
	if notifyFn == nil {
		notifyFn = beeep.Notify
	}
	return &BeeepNotifier{
		out:      consoleOut,
		notifyFn: notifyFn,
	}
}

func DefaultRarityNotifyToggles() obs.RarityNotifyToggles {
	return obs.RarityNotifyToggles{
		Type:        true,
		Operator:    true,
		Country:     true,
		Origin:      true,
		Destination: true,
	}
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

	messages := formatRareSighting(sighting, rarityFlag)
	for _, msg := range messages {
		_, _ = fmt.Fprintf(n.out, "%s\n%s\n", msg.header, msg.body)
		if err := n.notifyFn(msg.header, msg.body, assets.IconPNG); err != nil {
			_, _ = fmt.Fprintf(n.out, "warning: desktop notification failed: %v\n", err)
		}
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
	if toggles.Origin && rarities&obs.RareOrigin != 0 {
		flag |= obs.RareOrigin
	}
	if toggles.Destination && rarities&obs.RareDestination != 0 {
		flag |= obs.RareDestination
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
) []notifyMsg {
	var messages []notifyMsg

	// Check for type, operator and country.
	tocRarities := rarityFlag & obs.TocRarityMask
	tocMessage := getRareTocMessage(sighting, tocRarities)
	if tocMessage != nil {
		messages = append(messages, *tocMessage)
	}
	odRarities := rarityFlag & obs.OdRarityMask
	odMessage := getRareOdMessage(sighting, odRarities)
	if odMessage != nil {
		messages = append(messages, *odMessage)
	}

	return messages
}

func getRareTocMessage(sighting obs.AircraftSighting, tocRarities obs.RarityFlag) *notifyMsg {
	typeTag := sighting.TypeDesc
	if sighting.TypeShort != "" {
		typeTag = sighting.TypeShort
	}
	regAndCallsign := fmt.Sprintf("Reg %s, Callsign %s", sighting.LastFlightNo, sighting.Registration)
	distAndDirection := fmt.Sprintf("%3.0f %s", sighting.Distance, sighting.Direction)
	switch tocRarities { //nolint:exhaustive // NoRarity is filtered before calling formatRareSighting.
	case obs.RareType:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Type: %s", typeTag),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareOperator:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Operator: %s", sighting.Operator),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareCountry:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Country: %s", sighting.Country),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareType | obs.RareOperator:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Type & Operator: %s", typeTag),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Operator,
				regAndCallsign,
				distAndDirection),
		}
	case obs.RareType | obs.RareCountry:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Type & Country: %s", typeTag),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Country,
				regAndCallsign,
				distAndDirection),
		}
	case obs.RareOperator | obs.RareCountry:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Country & Operator: %s", sighting.Country),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Operator,
				regAndCallsign,
				distAndDirection),
		}
	case obs.RareType | obs.RareOperator | obs.RareCountry:
		return &notifyMsg{
			header: fmt.Sprintf("TRIFECTA: %s, %s", typeTag, sighting.Country),
			body: fmt.Sprintf(
				"%s\n%s\n%s",
				sighting.Operator,
				regAndCallsign,
				distAndDirection),
		}
	default:
		return nil
	}
}

func getRareOdMessage(sighting obs.AircraftSighting, odRarities obs.RarityFlag) *notifyMsg {
	regAndCallsign := fmt.Sprintf("Reg %s, Callsign %s", sighting.LastFlightNo, sighting.Registration)
	distAndDirection := fmt.Sprintf("%3.0f %s", sighting.Distance, sighting.Direction)
	switch odRarities { //nolint:exhaustive // NoRarity is filtered before calling formatRareSighting.
	case obs.RareOrigin:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Origin: %s", sighting.Flightroute.Origin.Airport),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareDestination:
		return &notifyMsg{
			header: fmt.Sprintf("Rare Destination: %s", sighting.Flightroute.Destination.Airport),
			body:   fmt.Sprintf("%s\n%s", regAndCallsign, distAndDirection),
		}
	case obs.RareOrigin | obs.RareDestination:
		return &notifyMsg{
			header: "Rare Origin and Destination",
			body: fmt.Sprintf(
				"%s -> %s\n%s\n%s",
				sighting.Flightroute.Origin.Airport,
				sighting.Flightroute.Destination.Airport,
				regAndCallsign,
				distAndDirection,
			),
		}
	default:
		return nil
	}
}
