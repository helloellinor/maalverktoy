package norront

import "strings"

// lightWords seldom take a beat: pronouns, articles, prepositions,
// conjunctions, and the verbs that only help another.
const lightWords = `
ek þú hann hon þat it ér vér vit þit þeir þær þau mik mér mín þik þér
þín sik sér oss okkr ykkr yðr hans hennar hánum honum hana henni þess
þeim þeira þeirar þeiri þann þá þar sá sú sjá þessi þessa þessu þetta
inn in ina ins inu inum hinn hin hitt hins er es en ok né ef at að a á í ór
af of um með við til frá fyr fyrir yfir undir eða nema sem svá þó þótt
unz því þvíat hvar hvat hvaðan hveim meðan þegar þaðan þanns þars þats
þeims þeirs þærs þás enn nú svát ept eptir hjá und áðr
það
em ert era eru ro var vas vart váru vera sé sér erat erut erumk
skal skalt skaltu skala skalat skalattu skulu skyli skylit skyldi skyldu
mun munt mundu munu muna munat myndi myndu mundi
hefi hefir hafa hafi hefik hefr hafði hafðu hafit kann kannt má mátt
mega megi mátti mætti kná knátt knáttu náir lét létu
`

// mediumWords can take a beat but give way to a noun: finite verbs,
// possessives, and small words that are now light, now not.
const mediumWords = `
minn mína mínar mínir míns mínu mínum þinn þína þínar þínir þíns þínu
þínum sinn sína sínar sínir síns sínu sínum mitt þitt sitt sinni sinna
hverr hver hvern hvers hvert hverju hverjan hverrar hvárt hvé engi engu
ekki eigi einn ein eitt eins einu einum einna eina annarr annan annars
annat ǫnnur ǫðru ǫðrum sumr suma sumir sumt upp út inni úti niðr fram
æ ey ávallt vel mjǫk þegi síð aptr heim opt oft oftar saman síðan svá
nema margr margs margt marga mǫrg mǫrgum allr allra
bað bar bað barsk batt bauð beið beit biðr bíðr berr bera beri berrat
biðk bjó brá brann braut brennr byggði býr býðr deyr dó dregr dreif drakk
drap drekkr drepr dugir dvelr eigut etr á átti áttu eiga ferr far fór
fóru fara farit fekk fell fellr fengu finnr fann fannk fannsk fundu flýgr
flaug fylgir fæddi fǿddi fáði fær fæsk frá gaf gáfu gakk gala gall galt
gekk gengu gengr gengusk gefa gefr gef gelr geldr gerði gerðu gerir gera
gerðisk getr gat gátu geta gladdi glepr glotti gnýr gól græt grét gættu
gættusk gáir hét hétu heitir heita heldr helt hendi hjó hittir hitta
hittusk hlær hló hneig hugði hugðu hugðak hugsar hygg hyggr hyggja hykk
heyrði hverfr hvarf hǫfðu hǫggr kallar kemr kømr kom kómu kvámu komu
komi kaus kjós kveða kveðr kvað kváðu knýr kyssti lá lágu lagði lǫgðu
lagðisk leggr leit leiðisk leikr leika leitar leitaði lifir lifa lifði
liggr liggja lítr litu losnar lýgr lýsti lætr láta láttu læt læri leyfa
mælir mælti mælta mæla mæli man manat mantu mæta nam námu nemr nemir
nem njóta njótir njóti nýtr nytak ræðr ráða ráðumk reið ríða ríðr reis
reisi reist renna rennr rann rísa rísat ríss rístr sat sátu sá sák sék
sér sét segir segja segi sagði sagðak sefr svaf sofa sendi selr seldi
sitr sitja skar skáru skein skelfr skínn skóp skópu skaut skýtr skiptir
skjálfa sló slær slítr slǫng snýr snýsk sprettr spurði spurðu spyr spyrr
stendr stóð stóðu standa stígr steig stelr stýrir søkkr søkkvisk svalt
sveik svimmr sýr sýnisk syngr taka tekr tók tóku talar telja telr teygðu
trúa trúi trúir treysti týr unna unni undi unir varð varðat verðr verða
verði verðit vaka vakir vakði vakta valði vann vinnr vinna varp verpr
varar vaxa vex óx vega vegr vá veg veit veita veitk veiztu veitstu vissi
vissu vissa vita viti vitir vituð vitu vil vill vildi vildu vili villtu
viltu vilt vilja velr vex þarf þarft þurfu þyrfti þegir þagði þiggr þrumir
þykkir þykkja þykkisk þótti þóttisk þóttumk þóttusk þylr þola þǫgðu ymr
yrkja æpir ǿpir ægir
`

var weights = func() map[string]weight {
	m := map[string]weight{}
	for _, w := range strings.Fields(mediumWords) {
		m[w] = medium
	}
	for _, w := range strings.Fields(lightWords) {
		m[w] = light
	}
	return m
}()
