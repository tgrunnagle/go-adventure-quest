package quest

import (
	"slices"
	"strings"

	"go-ws-server/pkg/engine/game_objects"
)

// slotCount is how many slots the hotbar of a hero has. The first one is number 1 in an action.
const slotCount = 4

// hotbar are the slots of a hero, each with the ID of an active skill or empty. No skill is in two of them. One that has
// lost its last rank keeps its slot, which then shows as empty and counts as free.
type hotbar [slotCount]string

// isActive reports whether there is an active skill with an ID.
func (p *progression) isActive(id string) bool {
	i := p.skill(id)
	return i >= 0 && p.skills[i].Active != nil
}

// isFree reports whether a slot of a hero has no skill that it has learned.
func (a *Actor) isFree(slot int) bool {
	id := a.slots[slot]
	return id == "" || a.ranks[levels.skill(id)] == 0
}

// fillSlots puts the active skills of which a hero now has a rank, and had none, in the first free slots, in the order of
// the file. One that has a slot stays there, and one for which there is none is in no slot.
func (a *Actor) fillSlots(before []int) {
	for i, rank := range a.ranks {
		id := levels.skills[i].ID
		if rank == 0 || before[i] > 0 || !levels.isActive(id) || slices.Contains(a.slots[:], id) {
			continue
		}
		for slot := range a.slots {
			if a.isFree(slot) {
				a.slots[slot] = id
				break
			}
		}
	}
}

// assign puts an active skill that a hero has learned in a slot, or empties the slot for an empty target. A skill that was
// in another slot changes places with what was in this one. It is saved with the next tick, like points that move.
func (a *Actor) assign(event *game_objects.GameEvent) {
	id, _ := event.Data[dataTarget].(string)
	number, _ := event.Data[dataSlot].(int)
	if number < 1 || number > slotCount || id != "" && (!levels.isActive(id) || a.ranks[levels.skill(id)] == 0) {
		return
	}
	next := a.slots
	if from := slices.Index(next[:], id); id != "" && from >= 0 {
		next[from] = next[number-1]
	}
	next[number-1] = id
	if next != a.slots {
		a.slots, a.hasMovedPoints = next, true
	}
}

// slotsText returns the slots as clients get them: the IDs of the skills in them, with an empty place for a free slot, such
// as "bash,,heavy,". It is a text since states are compared, and encoded outside the lock.
func (a *Actor) slotsText() string {
	shown := a.slots
	for slot := range shown {
		if a.isFree(slot) {
			shown[slot] = ""
		}
	}
	return strings.Join(shown[:], ",")
}

// savedSlots returns the slots as they are saved, or nil if all are empty.
func (bar hotbar) savedSlots() []string {
	if bar == (hotbar{}) {
		return nil
	}
	return bar[:]
}

// readSlots returns saved slots. A slot is empty whose skill this server does not know as an active one, or that has the
// skill of a slot before it.
func readSlots(saved []string) hotbar {
	var bar hotbar
	for slot, id := range saved[:min(len(saved), slotCount)] {
		if levels.isActive(id) && !slices.Contains(bar[:], id) {
			bar[slot] = id
		}
	}
	return bar
}

// firstSlots returns the slots of a hero from before there were any: the active skills that it has learned, in the order of
// the file.
func firstSlots(ranks []int) hotbar {
	var learned []string
	for i, rank := range ranks {
		if id := levels.skills[i].ID; rank > 0 && levels.isActive(id) {
			learned = append(learned, id)
		}
	}
	return readSlots(learned)
}
