package store

import "strings"

// brainRecallCommon is ordinary English and the jargon of writing and
// running software: a word on it never triggers prompt recall unless it is
// part of an entity's name that also has a word off it (ADR-111, amended
// 2026-11-29). A word written like a name ("Alert" mid-sentence, "SCOPE")
// is still just that word. Folded (FoldSearch), one per field.
//
// It is not a dictionary: a word missing from it is not a name until the
// prompt writes it like one (recallShaped), so the list only has to cover
// the words people capitalise, shout or set in CamelCase without meaning
// a name — the frequent ones, the headings and the tools every session
// uses.
var brainRecallCommon = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(brainRecallCommonWords) {
		m[w] = true
	}
	return m
}()

const brainRecallCommonWords = `
a able about above absolute absolutely accept accepted access according account accounts across act action actions active actually
add added adding addition additional address adds admin advance advanced advice affect after afternoon again against age agent agents
ago agree ahead ai aim air alert alerts alias aliases align alive all allow allowed allows almost alone along already alright also
alter alternative although always am among amount an analysis analyze and android angle angular annual another answer answers any
anybody anyone anything anyway anywhere api apis app apparently appear append apple application applications apply approach approve
approved apps april arch archive are area areas argument arguments around array arrive art article articles as ask asked asking asks
assert asset assets assign assistant assume async at attach attached attempt attention audio audit august auth author auto automatic
automatically automation available average avoid await away awesome back backend background backlog backup bad badge balance ban bank
bar base based bash basic basically batch be beat beautiful became because become bed been before began begin beginning behavior
behaviour behind being believe below benchmark best beta better between beyond big bigger biggest bill billing bin binary bit black
blank block blocked blocks blog blue board body book boolean boot border both bottom bought box brain branch branches brand break
breaking brew bridge brief bring brings broken brother brought browser bucket budget buffer bug bugs build builder building builds
built bump bun bundle business busy but button buttons buy by bye byte bytes c cache call called calling calls came camera campaign
can cancel cannot cant cap capacity caprock capture car card cards care careful carry case cases cast cat catch category cause
caused cd center central certain certainly chain chair chance change changed changelog changes changing channel channels chapter
character characters charge chart chat chatgpt cheap check checked checking checks child children choice choose chose chrome ci
city claim class classes clean cleanup clear clearly cli click client clients clock clone close closed closer cloud cluster code
codebase codex coffee cold collect color colour column columns come comes coming command commands comment comments commit commits
common community company compare comparison compile compiler complete completed completely complex component components compute
computer concept concern condition conditions config configuration configure confirm conflict conflicts connect connected connection
connections consider console const constant contact container containers contains content contents context continue contract contracts
control controller convert cookie cool copy core correct correctly cost costs could count counter country couple course cover coverage
cpu crash crashes crazy create created creates creating credit critical cron cross css csv current currently cursor custom customer
customers cut cycle daemon daily dark dashboard data database date dates day days db dead deal dear debug debugging december decide
decided decision decisions deep default defaults define defined definitely delay delete deleted deliver delivery demo deno deploy
deployed deployment depend dependencies dependency depends deprecated describe description design desk desktop detail details detect
dev develop developer developers development device devices diagram did didnt die diff difference different digital direct direction
directly directory disable disabled disk display distance do doc docker docs document documentation documents does doesnt dog doing
domain don done dont door double down download draft draw drive driver drop dry due dump during duty dynamic each early earth easier
easily east easy edge edit edited editing editor effect efficient effort either element elements else email emails empty enable
enabled encode end ending endpoint endpoints ends energy engine enough ensure enter entire entity entry env environment equal error
errors especially estimate etc even evening event events eventually ever every everybody everyone everything everywhere exact exactly
example examples except exception exchange exec execute exist existing exists exit expect expected expensive experience experiment
explain export expose express extend extension external extra eye face fact factor fail failed failing fails failure fair fall false
family far fast faster father favorite feature features february fee feed feedback feel few field fields figure file filename files
fill filter final finally financial find finding findings fine finish finished fire first fit fix fixed fixes fixing flag flags flat
flow focus folder folders follow following font food foot for force fork form format forms forward found four frame framework free
friday friend friends from front frontend full fully fun function functions further future game gap gate general generate generated
generic get gets getting git github gitignore gitlab give given gives giving global go goal goes going golang gone good google got
gpu grab graph great green grep grid group groups grow growth guard guess guide guy guys had half hand handle handler happen happened
happens happy hard hash has have haven having he head header headers health hear heart heavy hello help helper here hey hi hidden
hide high higher highlight him his history hit hold home homebrew hook hooks hope host hosting hot hour hours house how however html
http https huge human i icon id idea ideas ids if ignore image images impact implement implementation import important improve in
inbox include included includes including increase index info information init inline input insert inside install installed instance
instead int integer integration integrations interest interesting interface internal internet into invoice ios ip is isnt issue issues
it item items its itself january java javascript job jobs join json july jump june just keep key keyboard keys kill kind know known
kotlin label labels lag land language large last late later latest launch layer layout lazy lead learn least leave left legal length
less let lets letter level library license life light like likely limit limits line lines link links lint linter linux list listen
lists little live load loaded loading local lock log logic login logs long look looking looks loop lost lot lots love low lower mac
machine machines macos made mail main maintain major make makes making manage manager manual many map march mark market marketing
markdown master match matter max maximum may maybe me mean means measure media medium meet meeting member members memory menu merge
merged message messages meta method methods metric metrics middle might migrate migration mind mine minimum minor minute minutes
miss missing mobile mock mode model models modern module modules moment monday money monitor month monthly months more morning most
mother mount mouse move moved much multi multiple music must my mysql name named names native near need needed needs network never
new news next nextjs nice night nil no node nodejs non none nor normal north not note notes nothing notice notification notifications
november now npm null number numbers object objects obviously october of off offer office official offline often ok okay old on once
one ones online only onto open opened option optional options or order ordinary org original other others otherwise our out output
outside over overview own owner package packages page pages paid pain panel paper parallel param parameter parameters params parent
parse part partial parts party pass passed password past paste patch path paths pattern pay payment pdf peak pending people per
percent perfect performance perhaps period permission permissions person personal phase phone php pick picture piece pin pipeline
place plain plan plans platform play player please plugin plugins plus pm png pod point policy poll pool pop popular port position
positive possible post postgres posts power pr practice prefer preview previous price prices pricing primary print priority private
prs pro probably problem problems process processes prod product production products profile program progress project projects
prompt prompts proof proper property protocol prove provide provider proxy public publish pull purpose push put python quality query
question questions queue quick quickly quiet quite quota rails ram random range rate rather raw re reach react read reader reading
ready real really reason recent recently record records red redis reduce refactor reference refresh region register regular related
release released releases reload remember remote remove removed render repeat replace reply repo report reports repository request
requests require required reset resolve resource resources response rest restart result results resume retry return review right
risk road role roles roll room root route router routes row rows rule rules run runbook runner running runs runtime rust safe said
sale same sample saturday save saved say says scale scan schedule scheduled schema school scope score screen screenshot script
scripts scroll sdk search second secret secrets section security see seem seems seen select self sell send sending sense sent
september sequence series server servers service services session sessions set sets setting settings setup seven several share
shared shell shift ship shipped short should show shown shows shut side sidebar sign signal simple simply since single site size
skill skills skip slack sleep slow small smart snapshot so social socket software some somebody someone something sometimes somewhere
son soon sort sound source sources south space spam spec special speed spend split sql sqlite src stable stack stage staging stand
standard star start started starting starts state statement states static stats status stay step steps still stop storage store
story strange stream street string strings strong struct stuff style sub subject submit success such suggest sum summary sunday
super support sure swap swift switch sync system systems tab table tables tabs tag tags take taken takes talk target task tasks team
teams tech technical tell template term terminal terms test tested testing tests text than thank thanks that thats the their them
theme then there these they thing things think third this those though thought thread three through thursday ticket tier time timeout
times tiny tip title to today together token tokens told tomorrow too took tool tools top topic total touch track tracking traffic
trait transfer tree trend trigger true trust try trying tuesday turn tutorial twice two type types typescript ui under understand
unit unknown unless until up update updated updates upgrade upload upon url urls us usage use used useful user users uses using
usual usually utils ux valid validate value values var variable variables various vector vendor verify version versions very via
video view views visible voice vs vscode wait want wanted wants warn warning was watch way ways we web website wednesday week
weekend weekly weight weird welcome well went were west what whatever when where whether which while white who whole why wide widget
will win window windows wish with within without word words work worker workers workflow working works world worry worse worst
would wow write writing written wrong xcode xml yaml yarn yeah year years yes yesterday yet you young your yours yourself zero zip
zone zsh
`
