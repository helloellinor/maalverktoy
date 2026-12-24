package main

import (
	"slices"
	"strings"
	"testing"
)

// Kvar ordklassa som bøygjer seg, hev sine eigne rader.
func TestSamsvarOrdbokapi(t *testing.T) {
	for _, d := range []struct {
		klassa ordklassa
		merke  string
		vil    slot
	}{
		{klassePronomen, "Nominativ", nominativ},
		{klassePronomen, "Akkusativ", akkusativ},
		{klassePronomen, "", slotUkjend},
		{klasseDeterminativ, "Hankjoenn Eintal", samHankjoen},
		{klasseDeterminativ, "Hokjoenn Eintal", samHokjoen},
		{klasseDeterminativ, "Inkjekjoenn Eintal", samInkjekjoen},
		{klasseDeterminativ, "Fleirtal", samFleirtal},
		{klasseDeterminativ, "Komparativ", komparativ},
		{klasseDeterminativ, "", slotUkjend},
		{klasseKjenneord,
			"Positiv HankjoennHokjoenn Ubestemt Eintal", positiv},
		{klasseKjenneord, "Positiv Bestemt Eintal", samBunde},
		{klasseKjenneord, "Positiv Fleirtal", samFleirtal},
		{klasseKjenneord, "Superlativ Bestemt", superlativ},
	} {
		s := ordbokapiSlot(d.klassa, strings.Fields(d.merke))
		if s != d.vil {
			t.Errorf("%s %q: %q, vil ha %q", d.klassa.namn(),
				d.merke, slotNamn[s], slotNamn[d.vil])
		}
		if s != slotUkjend && !slices.Contains(slotRekkja[d.klassa], s) {
			t.Errorf("%s hev ikkje radi %q", d.klassa.namn(),
				slotNamn[s])
		}
	}
}

func TestSamsvarOrdbank(t *testing.T) {
	for tagg, vil := range map[string]slot{
		"adj pos m/f ub eint normert":  positiv,
		"adj pos mask ub eint normert": positiv,
		"adj pos fem ub eint normert":  samHokjoen,
		"adj pos nøyt ub eint normert": samInkjekjoen,
		"adj pos bu eint normert":      samBunde,
		"adj pos fl normert":           samFleirtal,
		"adj sup bu normert":           superlativ,
	} {
		if s := ordbankSlot(klasseKjenneord, tagg); s != vil {
			t.Errorf("%q: %q, vil ha %q", tagg, slotNamn[s],
				slotNamn[vil])
		}
	}
}

func TestSvenskSamsvar(t *testing.T) {
	for ledtext, vil := range map[string][]slot{
		"en":         {positiv},
		"ett":        {samInkjekjoen},
		"den/det/de": {samBunde, samBunde, samFleirtal},
		"":           {positiv},
	} {
		if s := svenskSamsvar(ledtext); !slices.Equal(s, vil) {
			t.Errorf("%q: %v, vil ha %v", ledtext, s, vil)
		}
	}
}
