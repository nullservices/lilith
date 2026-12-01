// lilith-probe prints what Lilith reads from the running game (read-only):
// build/offset table, area, level, difficulty, position and quest states.
package main

import (
	"fmt"
	"os"
	"sort"

	"github.com/hectorgimenez/d2go/pkg/data/quest"
	"github.com/hectorgimenez/d2go/pkg/data/skill"
	"github.com/hectorgimenez/d2go/pkg/data/stat"
	"github.com/hectorgimenez/d2go/pkg/data/state"
	"github.com/hectorgimenez/d2go/pkg/memory"
)

func main() {
	p, err := memory.NewProcess()
	if err != nil {
		fmt.Println("no game process:", err)
		os.Exit(1)
	}
	off := memory.CalculateOffsets(p)
	fmt.Printf("exe=%s base=%#x version=%d profile=%s\n", p.GetExePath(), p.GetModuleBaseAddressPtr(), off.Version, off.Profile)
	fmt.Printf("offsets: UnitTable=%#x UI=%#x QuestInfo=%#x Expansion=%#x WP=%#x\n", off.UnitTable, off.UI, off.QuestInfo, off.Expansion, off.WaypointTableOffset)

	gr := memory.NewGameReader(p)
	fmt.Println("InGame:", gr.InGame())
	d := gr.GetData()
	pu := d.PlayerUnit
	lvl, _ := pu.FindStat(stat.Level, 0)
	exp, _ := pu.FindStat(stat.Experience, 0)
	fmt.Printf("player=%q class=%v level=%d exp=%d area=%d (%s) pos=%v\n", pu.Name, pu.Class, lvl.Value, exp.Value, pu.Area, pu.Area.Area().Name, pu.Position)
	fmt.Printf("skills (%d): ", len(pu.Skills))
	for id, pts := range pu.Skills {
		fmt.Printf("%d:%s=%d ", id, skill.SkillNames[id], pts.Level)
	}
	fmt.Printf("\nleftSkill=%d rightSkill=%d\n", pu.LeftSkill, pu.RightSkill)
	full := func(id stat.ID) int { s, _ := pu.FindStat(id, 0); return s.Value }
	fmt.Printf("full stats: mf=%d gf=%d fireRes=%d coldRes=%d lightRes=%d poisonRes=%d fcr=%d frw=%d states=%v\n",
		full(stat.MagicFind), full(stat.GoldFind), full(stat.FireResist), full(stat.ColdResist), full(stat.LightningResist),
		full(stat.PoisonResist), full(stat.FasterCastRate), full(stat.FasterRunWalk), pu.States)
	fmt.Printf("isTown=%v monsters=%d objects=%d items=%d\n", pu.Area.IsTown(), len(d.Monsters), len(d.Objects), len(d.Inventory.AllItems))
	fmt.Printf("menus: %+v\n", d.OpenMenus)
	for _, m := range d.Monsters {
		if m.Type != "" && m.Type != "None" {
			fmt.Printf("monster name=%d type=%s pos=%v life=%d\n", m.Name, m.Type, m.Position, m.Stats[stat.Life])
		}
	}

	fmt.Printf("expChar=%d (>=3 means the expansion's tabs)\n", gr.GetExpChar())
	for _, ru := range gr.GetRawPlayerUnits() {
		sg, _ := ru.BaseStats.FindStat(stat.StashGold, 0)
		fmt.Printf("player unit id=%d name=%q main=%v area=%d sharedStashState=%v states=%v stashGold=%d\n",
			ru.UnitID, ru.Name, ru.IsMainPlayer, ru.Area, ru.States.HasState(state.Sharedstash), ru.States, sg.Value)
	}
	inv := d.Inventory
	fmt.Printf("stash: sharedPages=%d stashedGold=%v invGold=%d\n", inv.SharedStashPages, inv.StashedGold, inv.Gold)
	byLoc := map[string]int{}
	pages := map[int]int{}
	for _, it := range inv.AllItems {
		byLoc[string(it.Location.LocationType)]++
		if it.Location.LocationType == "shared_stash" {
			pages[it.Location.Page]++
		}
	}
	fmt.Printf("items by location: %v\nshared items by page: %v\n", byLoc, pages)

	var keys []int
	for q := range d.Quests {
		keys = append(keys, int(q))
	}
	sort.Ints(keys)
	for _, k := range keys {
		st := d.Quests[quest.Quest(k)]
		fmt.Printf("  quest %2d status=%#06x completed=%v\n", k, uint16(st), st.Completed())
	}
}
