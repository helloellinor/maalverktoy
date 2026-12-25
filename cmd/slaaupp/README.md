# slaaupp

Eitt ord inn, ti kjeldor ut.

```
slaaupp tilfang
```

```
  tilfang

  ● Norsk Ordbog 1873
      Tilfang  namnord, inkjekjønn
        norrønt:     tilfang
        maalføre:    Jæren, Nordland, Telemark
        1) Materiale, nødvendigt Forraad, f. Ex. til en Bygning …

  ● Norsk ordbank (nn)
      tilfang  subst nøyt appell  #96317
        tilfang                eint ub
        tilfanget              eint bu
        tilfanga               fl bu
        tilfangi               fl bu  ‹utanum 2012-normi›

  ● ordbokapi.org
      Nynorskordboka  substantiv, inkjekjøn
        upphav: norrønt tilfǫng
        1. mengd som skal nyttast til noko emne, vyrke stoff, materiale

  ● Mållekken
      Norskdansk-lista
        forråd tilfang
```

## Kjeldorne

| Namn | Kva | Kvar | Nett |
|---|---|---|---|
| `aasen` | Norsk Ordbog 1873, tolka | `bøker/ordbok/aasen-tolka.ndjson` | nei |
| `ordbank` | Norsk ordbank, nynorsk fullformliste | `~/vakt/data/…` | nei |
| `ordbokapi` | Nynorskordboka, Norsk Ordbok, Bokmålsordboka | `api.ordbokapi.org` | ja |
| `naob` | Det Norske Akademis ordbok | `naob.no` (bufra per ord) | fyrste gong |
| `nb` | nynorske sitat or 400 bøker, halvt lyrikk | `api.nb.no/dhlab` (bufra per ord) | fyrste gong |
| `wikiquote` | kjende sitat paa nn, no, da, sv, is | `*.wikiquote.org` (bufra per ord) | fyrste gong |
| `maallekken` | Dataordlista, Uppnorskingsordlista, Norskdansk-lista | `ivaraasen.no` | ja |
| `svenska` | SAOL og Svensk ordbok | `svenska.se/api` | ja |
| `dansk` | DDO, DanNet og ODS | `korpus.dsl.dk`, DanNet (lokal kopi) | fyrste gong |
| `islex` | ISLEX — islensk-nordisk ordbok, jamningar paa nynorsk, bokmaal, dansk, svensk, føroysk og finsk | `bøker/nedlasta/islex/` (`cmd/tolkislex`); elles `islex.arnastofnun.is` | nei |
| `sprotin` | Føroysk orðabók — heilt kasusparadigme, nummererte tydingar og bruksdøme | `sprotin.fo` | ja |

### DDO-upphav: `-ddo-mottak`

Den Danske Ordbog svarar 401 til alt som ikkje er ein nettlesar, so
«Oprindelse» — det einaste stadet dansk etymologi finst — er utanfor
rekkjevidd for eit program.

Men verktøyet *er* ein lesar, so me snur det. I staden for at slaaupp
gjeng ut paa netet, kjem sidone inn:

```sh
slaaupp -ddo-mottak :8123
```

Han skriv ut ein JS-snutt. Opna ordnet.dk i nettlesaren, lim snutten inn
i konsollen, og han hentar sidone med lesaren sine eigne kakor — same
upphav, so dei fylgja med av seg sjølve — og sender deim til mottaket,
som legg deim i `~/.cache/slaaupp/ddo/`.

Ingi kake gjeng ut or lesaren, og ingen ting gjeng gjenom ein tridje part.

ordnet.dk byrjar aa svara 202 med ei bot-utfordring naar ein spør for
tett. Baade snutten og mottaket kjenner det att og nektar aa lagra ei
side utan «Oprindelse» — ein tom buffer er betre enn ein gal.
| `wiktionary` | nordiske og germanske maal | norrønt, nynorsk, dansk, svensk og islandsk i `bøker/nedlasta/wiktionary/` (`cmd/tolkwiktionary`); `en.wiktionary.org` for ord fila ikkje hev | ja |
| `dalin` | Dalin, svensk 1850–53 — kviler | `bøker/nedlasta/svensk/` (`cmd/tolksvensk`) | nei |
| `soederwall` | Söderwall, gamalsvensk — kviler | same staden | nei |

Aasen stend fyrst av di han er domar. Ordbanken kodar statsnynorsk — han er
formsamling og kandidatrom, ikkje fasit. So kjem dei moderne norske
ordbøkerne, og til slutt grannemaali, som er jamføring og ikkje fasit.

Alle ti vert spurde samstundes. Ei kjelda som ikkje finst eller ikkje svarar
melder frå um seg sjølv og stoggar ikkje dei hine.

### Definisjonar og bruksdøme

**NAOB** er den djupaste for norskt: 27 tydingar for «hus», og litterære
sitat med verk og aarstal. Sida er server-teikna HTML utan botsperra, og
robots.txt segjer `Allow: /`; kvar artikkel vert henta ein gong og lagd i
`~/.cache/slaaupp/naob/`, so det same ordet aldri vert spurt tvo gonger.
Han deler bokmaalskolonna med Bokmaalsordboka: ho gjev formerne, han gjev
djupna.

**Svensk ordbok** er den rikaste for svenskt: full definisjon, tri bruksdøme per tyding,
faste frasar med utgreiding, og eit litterært sitat til kvart uppslagsord.
**Wiktionary** gjev tyding med døme og umsetjing der dei finst. **DanNet**
gjev danske definisjonar med døme og jamgode ord. **ordbokapi** gjev
tydingar og upphav.

### Um dei danske

Den danske bolken er sett saman av tri opne datasett, alle lasta ned ein
gong og lagde i buffermappa. Ingi av deim krev nettlesar:

| Datasett | Gjev oss | Lisens |
|---|---|---|
| `ddo-fullform` (DSL) | uppslagsord, alle bøygde former, ordklassa, artikkel-nr | DSL Åben Licens |
| `dannet-csv` (DSL/KU) | **definisjonar, bruksdøme og jamgode ord** | CC-BY-SA-4.0 |
| `ods-lemma` (DSL) | uppslagsord i Ordbog over det danske Sprog | DSL Åben Licens |

**Sjølve artiklane** i DDO og ODS kjem fraa `ws.dsl.dk`, tenesta attum
ordboksappen til DSL. Sidone paa ordnet.dk ligg attum ei botsperra.
Artikkelen vert henta fyrste gongen nokon slær upp ordet, og ligg sidan i
`ordnet-ddo/` og `ordnet-ods/` hjaa dei andre faste dataa, i mappa til
`SLAAUPP_ORDBANK` (`ordnet_folder.go`). Er ho ikkje sett, ligg dei i
buffermappa. Dei som laag der fyrr, vert kopierte naar tenaren startar, og
dei gamle stend att. Ein artikkel som ikkje finst, vert hugsa han òg. Det
gjeng høgst ein i sekundet i snitt, og dei som ikkje rakk fram, stend i ein
kø. Ordi lesaren spyr um paa fyrehand (`X-Prefetch`), og `articles=0` til
`/tyding`, som er for heile bøker, hentar ingen ting (`ordnet.go`).

DanNet hev dei same tydingane som DDO, men 37 297 av 60 578 er avkorta med
`…`. Dei vert aldri synte. Er artikkelen ikkje komen, stend DanNet der berre
naar alle tydingane til ordet er heile.

ODS — Ordbog over det danske Sprog — er den historiske, og det er det maalet
Aasen sjølv skreiv tydingarne sine paa. Difor er han ofte den beste
jamføringi.

## Bøygde former

Ordbanken løyser bøygningi, og grunnformi vert laant til dei kjeldorne som kom
tome att. Difor svarar Aasen på `boki` jamvel um han berre kjenner `Bok`:

```
$ slaaupp boki
  ● Norsk Ordbog 1873
      ← bok:  Bok  namnord, hokjønn
```

## Samanlikningsmatrisa

Kjeldorne gjeva kvar sin bit; matrisa set deim attmed kvarandre. Maali er
kolonnor, fakta er radar — bøygning, upphav, tyding, døme i same biletet:

```
$ slaaupp -former hus

  ┌─────────────────┬──────────────┬──────────────┬──────────────┬──────────────┐
  │ namnord         │ Aasen  hus   │ nynorsk  hus │ svensk  hus  │ dansk  hus   │
  ├─────────────────┼──────────────┼──────────────┼──────────────┼──────────────┤
  │ kjøn            │ inkjekjønn   │ inkjekjøn    │              │              │
  │ upphav          │ norrønt hús  │ norrønt hús  │              │              │
  ├─────────────────┼──────────────┼──────────────┼──────────────┼──────────────┤
  │ eintal ubunde   │              │ hus          │ hus          │ hus          │
  │ eintal bunde    │              │ huset        │ huset        │ huset        │
  │ fleirtal ubunde │              │ hus          │ hus          │ huse         │
  │ fleirtal bunde  │              │ husa · husi  │ husen        │ husene       │
  ├─────────────────┼──────────────┼──────────────┼──────────────┼──────────────┤
  │ tyding          │ 1) Huus, By… │ bygning (me… │ mindre bygg… │ personerne … │
  ├─────────────────┼──────────────┼──────────────┼──────────────┼──────────────┤
  │ døme            │              │              │ bygga hus    │ Denne sønda… │
  └─────────────────┴──────────────┴──────────────┴──────────────┴──────────────┘
```

Kolonnorne er **maal**, ikkje kjeldor. Nynorsk-kolonna er sett saman av
ordbanken (former) og Nynorskordboka og Norsk Ordbok (kjøn, upphav,
tyding); svensk av SAOL og SO; dansk av flexikon, DDO og DanNet. Sju
kjeldor vert til fem–seks kolonnor, og det er kolonnorne ein jamfører.

Homografar vert slegne saman i kolonna si — «bok» som tre og «bok» som
skrift stend i den same norske kolonna, med baae fleirtali under
«fleirtal ubunde». Vil ein sjaa kva som høyrer til kva, stend det uavkorta
under «alt frå kvar kjelda» paa nettsida, eller i den vanlege utskrifti i
terminalen.

Ordklassorne fær kvar si matrise. `hus` gjev tvo: namnordet og verbet
`huse`.

Kvar kjelda merkjer formerne sine paa sin eigen maate; alle vert omsette
til dei same radarne:

| Kolonne | Bøygning | Kjøn | Upphav |
|---|---|---|---|
| Aasen | hovudformer, § 207 (berre sterke verb) | ordboki | etymon-feltet |
| nynorsk | ordbanken sine ordmerke, + ordbokapi | ordbokapi | ordbokapi |
| bokmål | ordbokapi sine paradigme | ordbokapi | ordbokapi |
| svensk | SAOL sin böjningstabell | `ledtext`: «en»/«ett» | Wiktionary |
| dansk | flexikon si bitmaske | — | Wiktionary |
| norrønt, islandsk | — | — | Wiktionary |

Svensk og dansk kjøn og upphav er ikkje å faa frå Svenska Akademien eller
DSL i det heile — korkje SAOL, SO eller DSL sine datasett hava felti. Det
svenske kjønnet lyt difor lesast ut or bøygningstabellen: kjenneordet
framfor ubunden eintal, «ett glas» mot «en bok». Og upphavet kjem frå
Wiktionary, som er den einaste frie kjelda som hev det for desse tvo.

Svensk kjøn stend som «utrum (en)» og «nøytrum (ett)», ikkje som
hankjøn/hokjøn: svensk hev slege dei tvo saman, og ei norsk merkelapp der
ville vera ei påstand ordboki ikkje gjer.

**Aasen skriv alle tydingarne sine i eitt felt**, nummererte inne i
teksti: «1) Huus, Bygning til Opholdssted … 2) Hylster, Gjemme … 3)
Huusrum». Dei vert delte upp att, so tyding tvo hjaa Aasen stend paa same
rada som tyding tvo hjaa svenskarne. 4 231 av 43 151 artiklar er delte
soleis. Berre ei rekkja som byrjar paa 1 og aukar med eitt vert godteki —
elles ville «(Rietz 216)» verta lesen som tyding seks.

**Aasen fær berre bøygningsformer paa dei 212 sterke verbi med tri hovudformer.** Dei veike
hava endingar i staden for former — `aabryda → er, de` — og ei ending i ei
formkolonne er ei lygn. Namnord gjev han ingi bøygning for; kjønnet og
tydingi stend i staden.

**Svensk supinum stend i perfektum partisipp-rada** (`skrivit`, ikkje
`skriven`). Det er supinum som svarar til norskt «har skrive» og dansk
«har skrevet».

Terminalen klipper cellorne etter `COLUMNS`. Nettsida klipper lange celler
til tri linor; eit klikk foldar dei ut.

## Kasus — norrønt og islandsk

Dei moderne nordiske maali hava mist kasusbøygningi; norrønt og islandsk
hava henne enno. Difor fær namnordi tolv radar til, som berre kjem fram
naar noko fyller deim:

```
$ slaaupp -former arm

│                     │ nynorsk  arm │ svensk  arm │ dansk  arm │ norrønt  armr │
│ eintal ubunde       │ arm          │ arm         │ arm        │ armr          │
│ fleirtal ubunde     │ armar        │ armar       │ arme       │ armar         │
│ akkusativ eint. ub. │              │             │            │ arm           │
│ dativ eint. ub.     │              │             │            │ armi          │
│ dativ fl. ub.       │              │             │            │ ǫrmum         │
│ genitiv eint. ub.   │              │             │            │ arms          │
```

Dei fire fyrste radarne er nominativ — det er den einaste formi dei
moderne maali hava, og difor stend dei umerkte.

Formerne kjem frå Wiktionary sine bøygningstabellar. Dei lyt hentast frå
den **teikna** sida, ikkje frå wikiteksti: der stend berre malkallet
`{{non-decl-n-a|hús|…}}`, og aa rekna det ut sjølv ville vera aa skriva
Wiktionary sitt malverk paa nytt.

**Norrønt vert slege upp under si eigi skrivemaate.** Slær ein upp «hus»,
finn Wiktionary inkje norrønt — ordet heiter «hús». Aasen veit kva forma
er; ho stend i etymon-feltet hans, og ho vert laant til eit nytt uppslag.
Difor stend det «norrønt hús» i kolonneyverskrifti, ikkje «hus».

Ei prøva paa at det stemmer: `arm` gjev norrønt dativ fleirtal `ǫrmum`
med u-umlyd, som ein a-stamme skal.

## Etymologivising

```sh
slaaupp -upphav glass
```

Rotordet — det ordet maali kom frå — stend for seg sjølv med kjøn, tyding
og bøygning. Paa nettsida stend det i eit eige panel til høgre som fylgjer
med naar ein rullar; i terminalen øvst.

**Rotordet er ikkje alltid norrønt.** «Glass» kom med hansaen:

```
  lågtysk

      g l a s

  ↑ bokmål  av lavtysk glas beslektet med glans
  ↑ NAOB    fra middelnedertysk glas
  · svensk  lånt frå fransk «glace»
```

Me telja kva rot flest maal peika paa og syner den. Aasen sitt etymon-felt
tel dubbelt — det er det einaste som er eit reint datafelt og ikkje ein
tekst me lyt lesa oss til. Er roti norrøn, fylgjer heile kasusbøygningi
med; er ho lågtysk eller latinsk, kjem det Wiktionary hev for det maalet.

Pili segjer kva slag veg det er:

- **↑** maalet peikar paa rotordet
- **·** maalet kom ein annan veg

Det er prikkane som er verde eit blikk. I dømet yver kom svensk `glass`
gjenom fransk `glace` — det er eit anna ord enn dei tvo hine, og det ser
ein paa eitt blikk.

## Sitatvising

```sh
slaaupp -sitat hus
```

```
  NAOB
    1865   her gaar søen som store hus
           H. Schulze, Fra Lofoten og Solør
    1872   tømrede huse
           Henrik Ibsen, Kongs-Emnerne
    1879   kan jeg faa laant hus i nat?
           P.Chr. Asbjørnsen, Norske Folke- og Huldre-Eventyr
```

Sitati stend ordna etter maal, og innanfor kvart maal etter aarstal, so ein
ser korleis formi er nytta gjenom tidi.

Eitt av deim stend stort yverst — det er den eine linja ein tek med seg
frå uppslaget. Kva som er eit *fint* sitat lèt seg ikkje avgjera med visse,
men noko kann seiast: det skal vera ei heil setning og ikkje ei yverskrift
or OCR-en, det skal hava kjelda med aarstal, og det skal vera langt nok til
aa segja noko og stutt nok til aa lesast i eitt andedrag. Nynorske sitat
gjeng fyre — det er det maalet lesaren skriv.

### Kvar sitati kjem frå

| Kjelda | Maal | Slag |
|---|---|---|
| **Svensk ordbok** | svensk | *sentens* — ei linja redaktøren hev valt ut |
| **Wikiquote** | nn, no, da, sv, is | *sentens* — kjende linjor, med kjeldetype |
| **Nasjonalbiblioteket** | nynorsk | verselinjor og romanprosa, or 400 bøker |
| **NAOB** | bokmaal | bruksdøme med forfattar, verk og aar |
| **DanNet** | dansk | bruksdøme utan kjeldetilvising |

Svensk ordbok hev ein **sentens** yver kvart uppslagsord — ei litterær
linja ein redaktør hev sett dit med vilje. «Alla dessa dagar som kom och
gick, inte visste jag att de var livet.» Ingi norsk eller dansk ordbok
gjer det same, og det er den kjelda som saarast manglar.

Wikiquote er det næraste. Nykelen er at paa dei nordiske utgaavone er
**sitatteksti sjølve sidetittelen**, so `intitle:<ord>` gjev sitat med
ordet i, beinveges. Sida hev ein mal med opphav, kjelda og kjeldetype:

```
{{sitat|tekst=Velsigna du dag over fjordan.|opphav=Trygve Hoff
 |kjelde=Nordnorsk julesalme|kjeldetype=song}}
```

### Dikting fyre dagsnytt

Kjeldetypen er det som gjer utveljingi brukande. Ein `song`, eit `dikt`
eller ei `bok` er ein sentens; `avis`, `intervju`, `tv` og `debatt` er
dagsnytt. Dagsnytt vert **aldri** framheva — ikkje berre nedvurdert, men
utelukka. Det same gjeld sitat med NRK, Dagbladet, Aftonbladet, Politiken
og liknande som kjelda.

Poengi ligg slik: ei verselinja 110, ein sentens 100, eit avisutsegn ut.
So kjem maalet lesaren skriv (nynorsk 40), at det er ei heil setning med
kjelda og aarstal, og at det er kring femti til hundrad teikn.

Nasjonalbiblioteket gjev det Wikiquote ikkje hev — nynorsk lyrikk i mengd.
Korpuset er tri fjerdedelar `genres=poetry`, ein fjerdedel
`Skjønnlitteratur`: verselinjor er stuttare og meir sjølvstendige, og
difor betre aa lyfta fram. Teksti kjem or OCR og er ujamn; utveljingi
siktar det verste bort.

Døme paa kva som kjem ut:

```
$ slaaupp -sitat natt
      Eg stod bøygd over rekkja ei måneljos natt, medan sjøane fossa og braut.
      — Jakob Sande, Frå Sunnfjord til Rio : dikt, 1933

$ slaaupp -sitat hav
      Den blåe natta mørknar, og under kvite stjerner går land og hav i eitt.
      — Arnljot Eggen, Eld og is : dikt, 1951
```

## Vevvising

```sh
slaaupp -t
```

Det lyder paa `:8073` — aarstalet paa Norsk Ordbog, som bok-tenaren i
`cmd/tenar` hev `:8064` etter Norsk Grammatik. So kann baae staa uppe
samstundes. Vil du ha ein annan port, skriv han fast med `-t=:9000`,
eller set `SLAAUPP_TENAR` ein gong for alle i skalprofilen din.
`-tenar :8080` gjeld framleis og raar yver `-t`.

Same soknaden, same matrisa, teikna som HTML. Ei einaste sida med eit
søkjefelt; htmx hentar svaret medan du skriv.

Rekkjefylgdi paa sida er svaret si eigi rekkjefylgd: **upphavet fyrst**,
alltid — rotordet er det ein er ute etter — so det framheva sitatet, so
bøygningsmatrisa, so sitatlista, og heilt nedst den fulle utskrifti frå
kvar kjelda, samanfelt.

Arket er teikna etter Norsk Ordbog, Christiania 1873: fillepapir med
olivenstikk, jarngalleblekk som hev oksidert mot sepia, hårfine strekar i
staden for kassar, og hengjande innrykk paa artikkellinorne. Grammatiske
merke stend i sperra kapitélar; bøygningsformer i fastbreidd, som i eit
grammatikkskjema.

Éin farge finst paa heile arket, og han stend berre paa rotordet: blaaet i
eit biblioteksstempel. Rotpanelet er sett som eit stempelavtrykk, med
dobbel ramme og ein knapp halv grad paa skakke — eit stempel vert aldri
sett rett. Fyrstekolonna og yverskriftene i matrisa fylgja med naar ein
rullar sidelengs. htmx ligg i repoet
(`web/htmx.min.js`), so sida sjølv treng inkje nett — det er berre
kjeldorne som gjer det, og «berre lokale kjeldor» slær deim av.

Malarne er `web/sida.html` og `web/svar.html`, bakte inn i programfila med
`go:embed`. Terminalen og nettsida byggja paa den same `Matrise`-strukturen
(`matrise.go`), so dei kunna ikkje koma i utakt.

### Bak framdøra: `-grunn`

```sh
slaaupp -t=127.0.0.1:8091 -grunn /ordbok
```

Med `-grunn` ligg alle vegane under stigen: `/ordbok/`, `/ordbok/strom`,
`/ordbok/tyding`. Framdøra kann senda stigen vidare som han er, eller
taka han av sjølv; begge gjeng (`internal/grunn`). `/ordbok` utan
skråstrek vert sendt vidare til `/ordbok/`, so skrifti finst. Med
`127.0.0.1` i adressa naar berre framdøra og maskini sjølv tenaren.
`-ddo-mottak` fylgjer same grunnen.

### `/tyding`: tydingane som JSON

```
GET /tyding?ord=juletræet
GET /tyding?ord=bok&kjelder=aasen,ordbank
```

For lesaren i `cmd/tenar`. Fyrste og andre umgangen (grunnformerne)
som `/sok`, men utan matrisone: kvar kjelda med lemma, ordklassa,
kjønn, tydingar og upphav, eller dei rå linorne naar kjelda ikkje hev
strukturerte uppslag (`tydingsvar.go`).

`late` i svaret er kjeldone som ikkje rakk det, eller som sa 429 eller 5xx.
Er ho der, løner det seg aa spyrja att seinare.

### `/danish`: fraa dansk til norsk grunnord

`GET /danish?word=blev` gjev dei danske grunnordi eit prenta ord kann høyra
til, kvart med ordklassa og dei norske ordi det svarar til, det likaste
fyrst. Gamal skrivemaate gjeng. Alt er lokalt. Ordboki til Aasen rangerer
dei norske ordi; vantar ho, er rekkja veikare (`danish.go`).

### `/quotes`: sitati som kjem etterpaa

Wikiquote er tregast og gjev berre sitat. Sida (`/strom`) kjem difor i tvo
hendingar: `ferdig` naar alle dei hine hev svara, og `quotes` naar sitati
er med. Lesaren gjer det same med `/soga?ord=bok&quotes=0` og so
`/quotes?ord=bok` (`quotes.go`).

## Flagg

```
-berre aasen,svenska    berre desse kjeldorne
-utan-nett              hopp yver kjeldorne som krev nett
-former                 berre samanlikningsmatrisa
-sitat                  berre sitati, etter maal og aarstal
-upphav                 berre etymologien, med det norrøne ordet øvst
-json                   maskinlesande utskrift
-t                      køyr som vevtenar paa :8073
-t=:9000                ... paa ein annan port
-tenar :8080            det same, lang form
-tid 20s                tidsgrense for heile uppslaget
-aasen <stig>           den tolka Norsk Ordbog, sjaa «Bygging»
-ordbank <stig>         fullformlista til Norsk ordbank, sjaa «Bygging»
-grunn /ordbok          vegane ligg under denne stigen (bak framdøra)
```

Utgangskoden er `1` når ordet ikkje vart funne i nokor kjelda — soleis kann
verktøyet nyttast i eit skalprogram.

Kvar nettkjelda hev si eigi grensa innanfor `-tid`: 3 sekund, og 5 for
Wikiquote. Er ho ikkje ferdig daa, kjem svaret utan henne. Ei kjelda som
ikkje svarar paa 10 sekund, eller som me ikkje fær samband med paa 2,5,
kviler: ingen ventar paa henne, og tenaren prøver henne att i bakgrunnen,
høgst kvart tridje minutt. Dei siste 3 sekundi av `-tid` er sette av til
grunnformerne. Med `-berre` ventar uppslaget paa kjelda heile resten.
Sjaa `deadline.go` og `client.go`.

## Bygging

```sh
go build -o slaaupp .
ln -sf "$PWD/slaaupp" ~/.local/bin/slaaupp
```

Fyrste køyringi fyller buffermappa `~/.cache/slaaupp/` (kring 125 MB): ho
pakkar ordbanken ut, hentar dei tri Mållekken-listorne, og lastar ned dei tvo
danske. Sidan tek eit uppslag kring ein halv sekund.
Listorne vert henta på nytt når dei er ein månad gamle; slett fila i
buffermappa um du vil hava dei ferske straks.

Verktøyet finn ordboki ved å ganga uppover frå mappa si, so det verkar same
kvar det vert kalla frå. Ho ligg i `bøker/ordbok/aasen-tolka.ndjson`, og
ikkje i git; `cmd/tolkaasen` byggjer henne. `-aasen` yverstyrer staden, og
dernæst `SLAAUPP_AASEN`. Tenaren skriv i loggen kva fil han les.

ISLEX byggjer du med `go run ./cmd/tolkislex`; `SLAAUPP_ISLEX` yverstyrer
staden. Norrønt, nynorsk, dansk, svensk og islandsk or den engelske
Wiktionary byggjer du med `go run ./cmd/tolkwiktionary`
(`SLAAUPP_WIKTIONARY`): hev fila ordet, vert ikkje nettet spurt. `go run ./cmd/tolksvensk`
(`SLAAUPP_SVENSK`) byggjer Dalin, Söderwall og ei lista som gjev
grunnformi til kvar svensk form: `svenska` og `dalin` finn daa «flytta»
naar du slær upp «flyttat», utan Wiktionary. Zoëga (norrønt til engelsk, 1910) er ei fil aa henta:

```sh
curl -o bøker/ordbok/zoega.xml --create-dirs https://raw.githubusercontent.com/clemsciences/old_norse_dictionary_zoega/master/zoegas/dictionary.xml
```

`SLAAUPP_ZOEGA` yverstyrer staden. Han kviler i vanlege uppslag; lesaren
spyr honom naar teksten er norrøn, og `-berre zoega` kallar honom fram.

Fullformlista til Norsk ordbank (`fullform_nn.txt.xz`) ligg ikkje i git.
Verktøyet tek den fyrste av desse som er sett eller finst:

1. `-ordbank <stig>`
2. `SLAAUPP_ORDBANK`
3. `~/vakt/data/fullform_nn.txt.xz`
4. `~/.local/share/oslo-bergen-tagger/mtag/data/fullform_nn.txt.xz`

Ligg fila paa den tridje staden, treng ein tenar altso ikkje noko flagg.
Tenaren skriv i loggen kva fil han fann, eller at han vantar henne. Er
`-ordbank` eller `SLAAUPP_ORDBANK` sett til ei fil som ikkje finst, svarar
ikkje ordbanken, og dei andre stadene vert ikkje prøvde. `xz` lyt vera
innlagt; det trengst fyrste gongen lista vert pakka ut.
