"use strict";

// The online demo: the problem file is edited here, and planned by the Go
// program compiled to WebAssembly, in a worker (worker.js). Nothing leaves
// the browser; only the draft is kept, in its storage.

const examples = [
  { file: "problem.yaml", en: "A week of interviews", fr: "Une semaine d'entretiens" },
  { file: "simple.yaml", en: "A day of interviews", fr: "Une journée d'entretiens" },
  { file: "panel.yaml", en: "A selection panel", fr: "Une commission de recrutement" },
  { file: "rooms.yaml", en: "A day of interviews in three rooms", fr: "Une journée d'entretiens dans trois salles" },
  { file: "assessors.yaml", en: "One assessor among three", fr: "Un évaluateur parmi trois" },
  { file: "jobfair.yaml", en: "A job fair: three companies of six, by preference", fr: "Un forum des métiers : trois entreprises sur six, par préférence" },
  { file: "sitting.yaml", en: "A group exercise, then interviews", fr: "Un exercice collectif, puis des entretiens" },
  { file: "dinners.yaml", en: "Dinners where the guests mix", fr: "Des dîners où les convives se mélangent" },
  { file: "team.yaml", en: "A hiring team, two candidates at a time", fr: "Une équipe de recrutement, deux candidats à la fois" },
  { file: "session.yaml", en: "A recruiting session by half-days", fr: "Une séance de recrutement par demi-journées" },
  { file: "defences.yaml", en: "Defences before one of three juries", fr: "Des soutenances devant l'un de trois jurys" },
  { file: "show.yaml", en: "Recordings of a show", fr: "Les enregistrements d'une émission" },
  { file: "colloquium.yaml", en: "A colloquium", fr: "Un colloque" },
  { file: "roleplay.yaml", en: "Role-playing games", fr: "Des parties de jeu de rôle" },
  { file: "tour.yaml", en: "A tour of shoots in five cities", fr: "Une tournée de tournages dans cinq villes" },
  { file: "trip.yaml", en: "Two days away, by train", fr: "Deux jours de voyage en train" },
  { file: "trains.yaml", en: "One train or the other", fr: "Un train ou l'autre" },
  { file: "mentoring.yaml", en: "Student project mentoring", fr: "Mentorat de projets étudiants" },
];

// The objectives, in the order of AllObjectives in the program: the names
// are what the -objectives flag and the objectives key of the file take.
const objectives = [
  { name: "priorities", en: "Priorities first", fr: "Les priorités d'abord" },
  { name: "urgency", en: "The most urgent first", fr: "Les plus urgents d'abord" },
  { name: "complete-candidates", en: "Candidates who meet everybody", fr: "Candidats qui voient tout le monde" },
  { name: "guest-time", en: "Most time with the guests", fr: "Le plus de temps avec les invités" },
  { name: "meetings", en: "Meetings held", fr: "Rencontres tenues" },
  { name: "team-members", en: "Most team members at their meetings", fr: "Le plus de membres d'équipe à leurs rencontres" },
  { name: "fair-share", en: "Meetings shared out fairly, the worst served first", fr: "Rencontres réparties équitablement, les moins bien servis d'abord" },
  { name: "recruiter-fair-share", en: "Meetings shared out fairly between the recruiters, the worst served first", fr: "Rencontres réparties équitablement entre les recruteurs, les moins bien servis d'abord" },
  { name: "recruiters", en: "Fewest recruiters, day by day", fr: "Le moins de recruteurs, jour par jour" },
  { name: "recruiter-half-days", en: "Fewest half-days for recruiters", fr: "Le moins de demi-journées pour les recruteurs" },
  { name: "recruiter-places", en: "Fewest rooms for each recruiter", fr: "Le moins de salles pour chaque recruteur" },
  { name: "recruiter-visits", en: "Fewest comings for recruiters", fr: "Le moins de venues pour les recruteurs" },
  { name: "interviews", en: "Fewest interviews (group them)", fr: "Le moins d'entretiens (les grouper)" },
  { name: "recruiter-span", en: "Shortest presence of recruiters", fr: "Présence des recruteurs la plus courte" },
  { name: "recruiter-breaks", en: "Fewest gaps in recruiters' days", fr: "Le moins de trous dans les journées des recruteurs" },
  { name: "recruiter-idle", en: "Least free time in recruiters' days", fr: "Le moins de temps libre dans les journées des recruteurs" },
  { name: "recruiter-idle-spread", en: "Recruiters' free time as even as possible", fr: "Temps libre des recruteurs le plus égal possible" },
  { name: "recruiter-idle-max", en: "Least waiting, in a day, of the recruiter who waits most", fr: "Le moins d'attente possible, sur une journée, pour le recruteur qui attend le plus" },
  { name: "recruiter-crumbs", en: "No crumbs: the least free time in waits too short to be of use", fr: "Pas de miettes : le moins de temps libre perdu en attentes trop courtes pour servir" },
  { name: "recruiter-load", en: "Work shared out between the recruiters, the most loaded first", fr: "Travail réparti entre les recruteurs, le plus chargé d'abord" },
  { name: "panel-spread", en: "Juries of the same length", fr: "Des jurys de même longueur" },
  { name: "candidate-wait", en: "Least waiting for candidates", fr: "Le moins d'attente pour les candidats" },
  { name: "candidate-breaks", en: "Fewest gaps in candidates' days", fr: "Le moins de trous dans les journées des candidats" },
  { name: "candidate-day-end", en: "Candidates leave as early as possible", fr: "Les candidats repartent le plus tôt possible" },
  { name: "candidate-stay", en: "Candidates stay as short as possible", fr: "Les candidats restent le moins longtemps possible" },
  { name: "preferred-hours", en: "People received at the hours they prefer (prefers)", fr: "Des gens reçus aux heures qu'ils préfèrent (prefers)" },
  { name: "uncovered", en: "Somebody free to stand in for each appointment (stand-ins)", fr: "Quelqu'un de libre pour remplacer à chaque rendez-vous (stand-ins)" },
  { name: "busiest-day", en: "Each recruiter's interviews spread over the days", fr: "Les entretiens de chaque recruteur étalés sur les jours" },
  { name: "earliest", en: "Interviews as early as possible", fr: "Entretiens le plus tôt possible" },
  { name: "day-end", en: "Each day ends as early as possible", fr: "Chaque journée finit le plus tôt possible" },
  { name: "span", en: "Over as soon as possible", fr: "Tout fini le plus tôt possible" },
  { name: "changes", en: "Interviews of the start plan kept where they were", fr: "Entretiens du plan de départ gardés à leur place" },
  { name: "changed-agendas", en: "Fewest people whose agenda changes from the start plan", fr: "Le moins de personnes dont l'agenda change par rapport au plan de départ" },
  { name: "regret", en: "Preferences shared out fairly, the worst served first", fr: "Préférences réparties équitablement, les moins bien servis d'abord" },
  { name: "preferences", en: "The best scores the candidates gave", fr: "Les meilleures notes données par les candidats" },
  { name: "recruiter-shortfall", en: "Each recruiter brought to their minimum of meetings", fr: "Chaque recruteur amené à son minimum de rencontres" },
  { name: "encounters", en: "Most pairs of guests who sit together once", fr: "Le plus de convives qui se rencontrent" },
];

const texts = {
  en: {
    tagline: "You have everybody's availabilities: this makes the schedule, right here in your browser. Interviews, recordings, a colloquium, a tour…",
    privacy: "The planner runs on this computer: nothing you type is sent anywhere.",
    source: "Source code",
    guide: "User guide",
    problemHeading: "Your problem",
    examplesLabel: "Examples",
    editorLabel: "Problem file",
    editorHelp: "Who must meet whom, and when everybody is free, in YAML (or JSON). The comments of the examples explain every key. Tab indents; Esc then Tab leaves the editor.",
    aiHelp: "No time to learn the format? Give an AI assistant this prompt and your rules in plain words, then paste the file it writes here.",
    aiPrompt: "The prompt for an AI",
    tableSummary: "Add people from a table",
    tableHelp: "A CSV file saved from a spreadsheet, the answers to a form or a Framadate poll: one line for each person, with their name, whom they meet and when they are free. They are added to the file above, which keeps its settings; empty it first to start from nothing. The table stays in your browser.",
    tableDates: "Its dates:",
    tableDatesFound: "as the table tells",
    tableDatesDay: "day first (02/11 is in November)",
    tableDatesMonth: "month first (02/11 is in February)",
    importTable: "Choose the table",
    tableDone: "The people of the table are in the file: read it over, then check it.",
    startSummary: "Start from a plan",
    startHelp: "To plan again around appointments already sent: paste a plan file, import one, or take the last schedule computed here. Candidates with fixed: true keep their appointments exactly; the others may move.",
    useLast: "Take the last schedule",
    importFile: "Import a file",
    clearStart: "Clear",
    startLabel: "Plan file",
    fixAll: "Fix every appointment of this plan",
    notBefore: "No new interview before",
    from: "From",
    to: "To",
    timeLimit: "Search for at most",
    different: "Schedules to choose from",
    choice: (n) => `Schedule ${n}`,
    choiceHelp: "Each serves as well, at other times: compare them in the text output. Click one to see it, then “Take the last schedule” in “Start from a plan” makes its page and its table.",
    choiceAlone: "No other schedule was found that serves as well and is really different.",
    showScores: "Show the candidates' scores (choose), in the result and the table",
    periodHelp: "Leave the dates empty to plan the period of the file. The search also stops when it no longer improves.",
    plan: "Plan",
    check: "Check the file",
    checkHelp: "Check reads the file without planning anything: it counts what the file holds and names what looks like a slip of the pen. Nothing is sent anywhere, here as everywhere on this page.",
    checking: "Checking…",
    checkClean: "Nothing in the file looks like a slip of the pen.",
    checkDoubts: "The file holds together, and something in it is worth a look.",
    lateSummary: "On the day: we are late",
    lateHelp: "The interviews under way end late, and the rest of the day waits as little as it can, in the same order: see who is to be told a new time. It is about the last schedule computed here, or the plan file above.",
    lateBy: "Late by (minutes)",
    lateFor: "Who (empty: everybody)",
    lateNow: "The time it is (empty: now)",
    late: "Set the day again",
    lateNothing: "Plan first, or paste a plan file in “Start from a plan”: there is no schedule to set again.",
    lateOut: "Some appointments no longer fit in the day: they are listed in the text output.",
    awaySummary: "Somebody does not come",
    awayHelp: "Their appointments go to those who may stand in for them, at the times told: nobody is called but the candidates whom no one can receive. Write in the file who may replace whom: Ada: {stand-ins: [Bob, Cid]}. It is about the last schedule computed here, or the plan file above. “What if?” tells it for each recruiter, and changes nothing.",
    awayWho: "Who (several: with commas)",
    awayOn: "Which day (empty: all)",
    away: "Find stand-ins",
    awayNobody: "Who does not come? Write their name.",
    awayOut: "Nobody can hold some of the appointments: they are listed in the text output.",
    ifAway: "What if?",
    whySummary: "Why is somebody not received?",
    whyHelp: "What would be enough to receive them, the least change first: somebody to call back, a recruiter there half an hour longer, one more room, or who would have to be left out. It is about the last schedule computed here, or the plan file above, and changes nothing.",
    whyWho: "Which candidate",
    why: "Tell me why",
    whyNobody: "Who is not received? Write their name.",
    objectivesSummary: "Choose what counts",
    objectivesHelp: "Tick the objectives and order them: the first one decides, the next one only breaks ties, and so on. Nothing ticked leaves the objectives of the file, which is what you want in most cases; this is here for the cases of the literature, where the criterion is set by the problem.",
    objectivesReset: "Back to the file",
    objectiveUp: "Earlier",
    objectiveDown: "Later",
    chartsSummary: "How the objectives moved",
    chartsHelp: "One curve per objective, as the search improved the schedule. A step means a better schedule was found; a flat line to the end means the search found nothing better.",
    stop: "Stop",
    scheduleHeading: "The schedule",
    loading: "Loading the planner…",
    loadFailed: (m) => `The planner could not be loaded (${m}). Reload the page; if it persists, download the program.`,
    idle: "Choose an example or write your problem, then plan.",
    searching: (s, best) => (best ? `Searching for ${s} s. Best so far: ${best}…` : `Searching for ${s} s…`),
    done: (s) => `Finished after ${s} s.`,
    stoppedKept: "Stopped: here is the best schedule found.",
    stoppedNothing: "Stopped before any schedule was found.",
    error: "The problem cannot be planned:",
    errorLine: "The line is selected in the editor.",
    alerts: "Some fixed appointments no longer hold: the details are at the top of the text output.",
    legend: "One row per person, one colour per candidate. Hatched: a fixed appointment.",
    legendCandidates: "One row per candidate, one colour per person: the gaps of a row are the waits. Hatched: a fixed appointment.",
    viewsLabel: "Rows",
    viewRecruiters: "By recruiter",
    viewCandidates: "By candidate",
    oneDay: "The day",
    allPlanned: "All meetings are planned.",
    allNeeded: "All the meetings that were needed are planned.",
    planLater: "To plan later:",
    guestsAway: "Guests who are not there:",
    teamsAway: "Optional meetings with a team, not held:",
    membersAway: "Team members who are not there:",
    absent: "Impossible, available at no time of the period:",
    impossible: "Impossible, never free together long enough:",
    far: "Impossible, never free together long enough once the journey from where the day starts, or to where it ends, is counted (starts-at, ends-at):",
    noRoom: "Impossible, no room holds everybody and is free when they are:",
    empty: "No interview could be planned.",
    textSummary: "Text output of the program",
    downloadsLabel: "Download:",
    dlSchedule: "the schedule (text)",
    dlPage: "the page to print (one for each person)",
    dlTable: "the table (CSV, for a spreadsheet)",
    dlCalendar: "the calendar (ICS)",
    dlPlan: "the plan (JSON)",
    dlRest: "the problem left for later (YAML)",
    dlProblem: "the problem (YAML)",
    contactTitle: "A problem, an idea?",
    contactHelp:
      "Copy the link of your case, or download its file, and send it to me: by a message on LinkedIn, or in an issue on GitHub if you have an account. The link and the file hold the whole problem: use made-up names, an issue is public.",
    copyLink: "Copy the link of my case",
    downloadProblem: "Download my file",
    writeLinkedIn: "Write to me on LinkedIn",
    openIssue: "Open an issue on GitHub",
    linkCopied: "The link is copied: paste it in your message. It opens this page with your problem.",
    linkShown: "Copy this link: it opens this page with your problem.",
    linkLong: "The link is long: some messages cut it. Send the file as well.",
    linkFailed: "This browser cannot make the link: download the file instead.",
    linkLoaded: "The problem comes from the link you opened.",
    linkBroken: "The link is damaged or incomplete: the problem could not be read.",
    limitsTitle: "What this demo does not do",
    limitCores: "It searches on one processor core, for at most 5 minutes. The program uses every core, for as long as you want, and does better on large problems.",
    limitFiles: "It reads and writes no file on your computer: plans and results are imported and downloaded. Only your draft is kept, in this browser.",
    limitProgram: "For regular use, in scripts or with Ctrl+C to stop, download the program: same files, same results.",
    download: "Download the program",
    documentation: "Documentation",
    exampleFailed: (f) => `The example ${f} could not be loaded.`,
    importFailed: "This file could not be read.",
  },
  fr: {
    tagline: "Vous avez les disponibilités de chacun : ceci fait le planning, ici, dans votre navigateur. Entretiens, enregistrements, colloque, tournée…",
    privacy: "Le calcul se fait sur cet ordinateur : rien de ce que vous tapez n'est envoyé.",
    source: "Code source",
    guide: "Mode d'emploi",
    problemHeading: "Votre problème",
    examplesLabel: "Exemples",
    editorLabel: "Fichier problème",
    editorHelp: "Qui doit rencontrer qui, et quand chacun est libre, en YAML (ou JSON). Les commentaires des exemples expliquent chaque clé. Tab indente ; Échap puis Tab quitte l'éditeur.",
    aiHelp: "Pas le temps d'apprendre le format ? Donnez cette consigne et vos règles en français courant à un assistant IA, puis collez ici le fichier qu'il écrit.",
    aiPrompt: "La consigne pour une IA",
    tableSummary: "Ajouter les personnes d'un tableau",
    tableHelp: "Un fichier CSV enregistré depuis un tableur, les réponses à un formulaire ou un sondage Framadate : une ligne par personne, avec son nom, qui elle rencontre et quand elle est libre. Elles s'ajoutent au fichier ci-dessus, qui garde ses réglages ; videz-le d'abord pour partir de rien. Le tableau reste dans votre navigateur.",
    tableDates: "Ses dates :",
    tableDatesFound: "comme le tableau l'indique",
    tableDatesDay: "le jour d'abord (02/11 est en novembre)",
    tableDatesMonth: "le mois d'abord (02/11 est en février)",
    importTable: "Choisir le tableau",
    tableDone: "Les personnes du tableau sont dans le fichier : relisez-le, puis vérifiez-le.",
    startSummary: "Partir d'un plan",
    startHelp: "Pour replanifier autour de rendez-vous déjà envoyés : collez un fichier plan, importez-en un, ou reprenez le dernier planning calculé ici. Les candidats en fixed: true gardent exactement leurs rendez-vous ; les autres peuvent bouger.",
    useLast: "Reprendre le dernier planning",
    importFile: "Importer un fichier",
    clearStart: "Effacer",
    startLabel: "Fichier plan",
    fixAll: "Figer tous les rendez-vous de ce plan",
    notBefore: "Aucun nouvel entretien avant le",
    from: "Du",
    to: "Au",
    timeLimit: "Chercher au plus",
    different: "Plannings au choix",
    choice: (n) => `Planning ${n}`,
    choiceHelp: "Chacun sert aussi bien, à d'autres heures : comparez-les dans la sortie texte. Cliquez sur l'un d'eux pour le voir, puis « Reprendre le dernier planning », dans « Partir d'un plan », permet de faire sa page et son tableau.",
    choiceAlone: "Aucun autre planning trouvé ne sert aussi bien en étant vraiment différent.",
    showScores: "Afficher les notes des candidats (choose), dans le résultat et le tableau",
    periodHelp: "Laissez les dates vides pour planifier la période du fichier. La recherche s'arrête aussi quand elle ne s'améliore plus.",
    plan: "Planifier",
    check: "Vérifier le fichier",
    checkHelp: "La vérification lit le fichier sans rien planifier : elle compte ce qu'il contient et nomme ce qui ressemble à une faute de frappe. Rien n'est envoyé nulle part, ici comme ailleurs sur cette page.",
    checking: "Vérification…",
    checkClean: "Rien dans le fichier ne ressemble à une faute de frappe.",
    checkDoubts: "Le fichier tient debout, et quelque chose dedans mérite un coup d'œil.",
    lateSummary: "Le jour même : on est en retard",
    lateHelp: "Les entretiens en cours finissent en retard, et la suite de la journée attend le moins possible, dans le même ordre : voyez qui prévenir d'une nouvelle heure. Il s'agit du dernier planning calculé ici, ou du fichier plan ci-dessus.",
    lateBy: "Retard (en minutes)",
    lateFor: "Qui (vide : tout le monde)",
    lateNow: "L'heure qu'il est (vide : maintenant)",
    late: "Recaler la journée",
    lateNothing: "Planifiez d'abord, ou collez un fichier plan dans « Partir d'un plan » : il n'y a pas de planning à recaler.",
    lateOut: "Des rendez-vous ne tiennent plus dans la journée : ils sont listés dans la sortie texte.",
    awaySummary: "Quelqu'un ne vient pas",
    awayHelp: "Ses rendez-vous vont à ceux qui peuvent le remplacer, aux heures annoncées : on ne rappelle que les candidats que personne ne peut recevoir. Écrivez dans le fichier qui peut remplacer qui : Ada: {stand-ins: [Bob, Cid]}. Il s'agit du dernier planning calculé ici, ou du fichier plan ci-dessus. « Et si… ? » le dit pour chaque recruteur, et ne change rien.",
    awayWho: "Qui (plusieurs : avec des virgules)",
    awayOn: "Quel jour (vide : tous)",
    away: "Trouver des remplaçants",
    awayNobody: "Qui ne vient pas ? Écrivez son nom.",
    awayOut: "Personne ne peut tenir certains rendez-vous : ils sont listés dans la sortie texte.",
    ifAway: "Et si… ?",
    whySummary: "Pourquoi n'est-il pas reçu ?",
    whyHelp: "Ce qui suffirait pour le recevoir, le plus petit changement d'abord : quelqu'un à rappeler, un recruteur présent une demi-heure de plus, une salle de plus, ou qui devrait laisser sa place. Il s'agit du dernier planning calculé ici, ou du fichier plan ci-dessus, et rien ne change.",
    whyWho: "Quel candidat",
    why: "Dites-moi pourquoi",
    whyNobody: "Qui n'est pas reçu ? Écrivez son nom.",
    objectivesSummary: "Choisir ce qui compte",
    objectivesHelp: "Cochez les objectifs et ordonnez-les : le premier décide, le suivant ne sert qu'à départager, et ainsi de suite. Rien de coché laisse les objectifs du fichier, ce qui convient dans presque tous les cas ; ceci est là pour les cas de la littérature, où le critère est imposé par le problème.",
    objectivesReset: "Revenir au fichier",
    objectiveUp: "Plus tôt",
    objectiveDown: "Plus tard",
    chartsSummary: "Comment les objectifs ont évolué",
    chartsHelp: "Une courbe par objectif, au fil des améliorations. Une marche signifie qu'un meilleur planning a été trouvé ; une ligne plate jusqu'au bout signifie que la recherche n'a rien trouvé de mieux.",
    stop: "Arrêter",
    scheduleHeading: "Le planning",
    loading: "Chargement du planificateur…",
    loadFailed: (m) => `Le planificateur n'a pas pu être chargé (${m}). Rechargez la page ; si ça persiste, téléchargez le programme.`,
    idle: "Choisissez un exemple ou écrivez votre problème, puis planifiez.",
    searching: (s, best) => (best ? `Recherche depuis ${s} s. Meilleur résultat : ${best}…` : `Recherche depuis ${s} s…`),
    done: (s) => `Terminé en ${s} s.`,
    stoppedKept: "Arrêté : voici le meilleur planning trouvé.",
    stoppedNothing: "Arrêté avant qu'un planning soit trouvé.",
    error: "Le problème ne peut pas être planifié :",
    errorLine: "La ligne est sélectionnée dans l'éditeur.",
    alerts: "Des rendez-vous figés ne tiennent plus : le détail est en tête de la sortie texte.",
    legend: "Une ligne par personne, une couleur par candidat. Hachuré : un rendez-vous figé.",
    legendCandidates: "Une ligne par candidat, une couleur par personne : les trous d'une ligne sont les attentes. Hachuré : un rendez-vous figé.",
    viewsLabel: "Lignes",
    viewRecruiters: "Par recruteur",
    viewCandidates: "Par candidat",
    oneDay: "La journée",
    allPlanned: "Toutes les rencontres sont planifiées.",
    allNeeded: "Toutes les rencontres nécessaires sont planifiées.",
    planLater: "À planifier plus tard :",
    guestsAway: "Invités absents :",
    teamsAway: "Rencontres facultatives avec une équipe, non tenues :",
    membersAway: "Membres d'équipe absents :",
    absent: "Impossible, disponible à aucun moment de la période :",
    impossible: "Impossible, jamais libres ensemble assez longtemps :",
    far: "Impossible, jamais libres ensemble assez longtemps une fois compté le trajet depuis le lieu où la journée commence, ou vers celui où elle finit (starts-at, ends-at) :",
    noRoom: "Impossible, aucune salle ne contient tout le monde en étant libre en même temps :",
    empty: "Aucun entretien n'a pu être planifié.",
    textSummary: "Sortie texte du programme",
    downloadsLabel: "Télécharger :",
    dlSchedule: "le planning (texte)",
    dlPage: "la page à imprimer (une par personne)",
    dlTable: "le tableau (CSV, pour un tableur)",
    dlCalendar: "l'agenda (ICS)",
    dlPlan: "le plan (JSON)",
    dlRest: "le problème restant (YAML)",
    dlProblem: "le problème (YAML)",
    contactTitle: "Un souci ? Une idée ?",
    contactHelp:
      "Copiez le lien de votre cas, ou téléchargez son fichier, et envoyez-le-moi : par un message sur LinkedIn, ou dans une issue sur GitHub si vous avez un compte. Le lien et le fichier contiennent tout le problème : utilisez des noms inventés, une issue est publique.",
    copyLink: "Copier le lien de mon cas",
    downloadProblem: "Télécharger mon fichier",
    writeLinkedIn: "M'écrire sur LinkedIn",
    openIssue: "Ouvrir une issue sur GitHub",
    linkCopied: "Le lien est copié : collez-le dans votre message. Il ouvre cette page avec votre problème.",
    linkShown: "Copiez ce lien : il ouvre cette page avec votre problème.",
    linkLong: "Le lien est long : certaines messageries le coupent. Envoyez aussi le fichier.",
    linkFailed: "Ce navigateur ne sait pas fabriquer le lien : téléchargez plutôt le fichier.",
    linkLoaded: "Le problème vient du lien que vous avez ouvert.",
    linkBroken: "Le lien est abîmé ou incomplet : le problème n'a pas pu être lu.",
    limitsTitle: "Ce que la démo ne fait pas",
    limitCores: "Elle cherche sur un seul cœur du processeur, 5 minutes au plus. Le programme utilise tous les cœurs, aussi longtemps que vous voulez, et fait mieux sur les gros problèmes.",
    limitFiles: "Elle ne lit ni n'écrit aucun fichier de votre ordinateur : les plans et les résultats s'importent et se téléchargent. Seul votre brouillon est gardé, dans ce navigateur.",
    limitProgram: "Pour un usage régulier, dans des scripts ou avec Ctrl+C pour arrêter, téléchargez le programme : mêmes fichiers, mêmes résultats.",
    download: "Télécharger le programme",
    documentation: "Documentation",
    exampleFailed: (f) => `L'exemple ${f} n'a pas pu être chargé.`,
    importFailed: "Ce fichier n'a pas pu être lu.",
  },
};

// Browser storage may be missing or refused: the page works without it.
const store = {
  get(key) {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  },
  set(key, value) {
    try {
      localStorage.setItem(key, value);
    } catch {
      // nothing to keep
    }
  },
};

const $ = (id) => document.getElementById(id);

let lang = store.get("igy.lang") || ((navigator.language || "en").toLowerCase().startsWith("fr") ? "fr" : "en");

function t(key, ...args) {
  const value = texts[lang][key] ?? texts.en[key];
  return typeof value === "function" ? value(...args) : value;
}

// The state of the page.
let worker = null;
let ready = false;
let running = false;
let checking = false; // the run in flight is a -check, which returns a report and no schedule
let importing = false; // it is an -import, which returns the problem file
let postponing = ""; // it is a -late or an -away, whose report says who is to be told: the note for what is lost
let asking = false; // it is an -if-away or a -why, which changes nothing
let startedAt = 0;
let ticker = 0;
let status = { key: "loading", args: [] };
let progressText = "";
let best = null; // {text, plan, table, page, rest}: the best schedule so far, while searching
let lastPlan = ""; // the plan of the last schedule, for "take the last schedule"
let currentExample = store.get("igy.example") || examples[0].file;
let loadedExample = ""; // the example as loaded, to follow the language while untouched
let loading = 0; // the last example asked for: an earlier one that arrives late is ignored
let downloadURLs = [];
let chosen = readChosen(); // the objectives picked here, in order; empty: the file decides
let curve = []; // the progress of the run: {seconds, scores}, oldest first
let drawing = 0; // the last time the charts were drawn, to draw them at most twice a second
let ranFor = 0; // the seconds the search lasted, to scale the curves on the whole of it

// ---------- texts and language

function applyTexts() {
  document.documentElement.lang = lang;
  $("guide").href = `https://github.com/FrederickFrance/igiveyouarendezvous/blob/main/${lang === "fr" ? "GUIDE.fr.md" : "GUIDE.md"}`;
  $("ai-prompt").href = `https://github.com/FrederickFrance/igiveyouarendezvous/blob/main/prompt/${lang === "fr" ? "fr.md" : "en.md"}`;
  for (const element of document.querySelectorAll("[data-i18n]")) {
    element.textContent = t(element.dataset.i18n);
  }
  for (const button of document.querySelectorAll("[data-lang]")) {
    button.setAttribute("aria-pressed", String(button.dataset.lang === lang));
  }
  for (const element of document.querySelectorAll("[data-i18n-label]")) {
    element.setAttribute("aria-label", t(element.dataset.i18nLabel));
  }
  renderExamples();
  renderObjectives();
  renderCharts();
  renderStatus();
  updateButtons();
  if (best) {
    renderBoard(best.plan);
    renderDownloads(best);
  }
}

function setLanguage(next) {
  const untouched = $("problem").value === loadedExample;

  lang = next;
  store.set("igy.lang", next);
  applyTexts();

  if (untouched && currentExample) {
    loadExample(currentExample); // the same example, in the new language
  }
}

// ---------- examples and editor

function renderExamples() {
  const list = document.querySelector(".example-list");
  list.replaceChildren(
    ...examples.map((example) => {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = example[lang];
      button.setAttribute("aria-pressed", String(example.file === currentExample));
      button.addEventListener("click", () => loadExample(example.file));
      return button;
    }),
  );
}

async function loadExample(file) {
  const ticket = ++loading;

  try {
    const response = await fetch(lang === "fr" ? `examples/fr/${file}` : `examples/${file}`);
    if (!response.ok) {
      throw new Error(response.statusText);
    }
    const text = await response.text();
    if (ticket !== loading) {
      return; // another example was asked for meanwhile
    }
    $("problem").value = text;
    loadedExample = $("problem").value;
    currentExample = file;
    store.set("igy.example", file);
    store.set("igy.problem", $("problem").value);
    renderExamples();
  } catch {
    showError(t("exampleFailed", file));
  }
}

function setupEditor(editor) {
  let leaving = false; // Esc then Tab leaves the editor, for keyboard users

  editor.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      leaving = true;
      return;
    }
    if (event.key === "Tab" && !event.shiftKey && !event.ctrlKey && !event.altKey && !event.metaKey && !leaving) {
      event.preventDefault();
      editor.setRangeText("  ", editor.selectionStart, editor.selectionEnd, "end");
      editor.dispatchEvent(new Event("input"));
    }
    leaving = false;
  });
}

function selectLine(editor, n) {
  const lines = editor.value.split("\n");
  if (n < 1 || n > lines.length) {
    return;
  }
  const start = lines.slice(0, n - 1).reduce((sum, line) => sum + line.length + 1, 0);
  editor.focus();
  editor.setSelectionRange(start, start + lines[n - 1].length);
  const lineHeight = parseFloat(getComputedStyle(editor).lineHeight) || 20;
  editor.scrollTop = Math.max(0, (n - 4) * lineHeight);
}

// ---------- the objectives chosen here

function readChosen() {
  const saved = (store.get("igy.objectives") || "").split(",").filter((name) => name !== "");

  return saved.filter((name) => objectives.some((obj) => obj.name === name));
}

function setChosen(next) {
  chosen = next;
  store.set("igy.objectives", chosen.join(","));
  renderObjectives();
}

// renderObjectives lists the objectives chosen here first, in their order,
// then the others: a checkbox each, and two buttons to move a chosen one.
function renderObjectives() {
  const rest = objectives.filter((obj) => !chosen.includes(obj.name)).map((obj) => obj.name);
  const rows = [...chosen, ...rest].map((name, i) => {
    const obj = objectives.find((o) => o.name === name);
    const rank = chosen.indexOf(name);
    const row = document.createElement("div");
    row.className = rank < 0 ? "objective" : "objective is-chosen";

    const check = document.createElement("label");
    check.className = "check";
    const box = document.createElement("input");
    box.type = "checkbox";
    box.checked = rank >= 0;
    box.addEventListener("change", () =>
      setChosen(box.checked ? [...chosen, name] : chosen.filter((c) => c !== name)),
    );
    const text = document.createElement("span");
    text.textContent = rank < 0 ? obj[lang] : `${rank + 1}. ${obj[lang]}`;
    const code = document.createElement("code");
    code.textContent = name;
    check.append(box, text, code);
    row.append(check);

    if (rank >= 0) {
      row.append(
        moveButton("\u25B2", t("objectiveUp"), rank, rank - 1),
        moveButton("\u25BC", t("objectiveDown"), rank, rank + 1),
      );
    }

    return row;
  });

  $("objective-list").replaceChildren(...rows);
}

function moveButton(sign, title, from, to) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "move";
  button.textContent = sign;
  button.title = title;
  button.setAttribute("aria-label", title);
  button.disabled = to < 0 || to >= chosen.length;
  button.addEventListener("click", () => {
    const next = [...chosen];
    [next[from], next[to]] = [next[to], next[from]];
    setChosen(next);
  });

  return button;
}

// ---------- the curves of the objectives

// scoreValue formats a value as the program would: hours and minutes for a
// duration, the count as it is otherwise.
function scoreValue(score) {
  if (score.unit === "percent") {
    return `${score.value} %`;
  }

  if (score.unit !== "minutes") {
    return String(score.value);
  }

  const hours = Math.floor(score.value / 60);
  const minutes = String(score.value % 60).padStart(2, "0");

  return hours === 0 ? `${score.value} min` : `${hours}h${minutes}`;
}

// onProgress keeps one report of the search and refreshes the page.
function onProgress(report) {
  curve.push(report);
  progressText = report.scores
    .slice(0, 3)
    .map((score) => `${score.label} ${scoreValue(score)}`)
    .join(", ");
  renderStatus();

  const now = performance.now();
  if (now - drawing > 500) {
    drawing = now;
    renderCharts();
  }
}

function renderCharts() {
  const box = $("charts-box");
  if (curve.length === 0) {
    box.hidden = true;
    $("charts").replaceChildren();

    return;
  }

  box.hidden = false;
  $("charts").replaceChildren(
    ...curve[curve.length - 1].scores.map((score, i) => chart(i, score)),
  );
}

// chart draws the values of criterion i as a step line: time from left to
// right, the value up, each step an improvement.
function chart(i, last) {
  const width = 300;
  const height = 64;
  const points = curve.map((report) => ({ x: report.seconds, y: report.scores[i].value }));
  // The whole of the search, so that a flat line to the right really means
  // that nothing better was found in all that time.
  const until = Math.max(points[points.length - 1].x, ranFor || (performance.now() - startedAt) / 1000, 1);
  const low = Math.min(...points.map((p) => p.y));
  const high = Math.max(...points.map((p) => p.y));
  const range = high - low;
  const at = (p) => [
    (p.x / until) * (width - 2) + 1,
    range === 0 ? height / 2 : height - 10 - ((p.y - low) / range) * (height - 22),
  ];

  let path = "";
  let previous = null;

  for (const point of points) {
    const [x, y] = at(point);
    if (previous === null) {
      path = `M ${x.toFixed(1)} ${y.toFixed(1)}`;
    } else {
      path += ` L ${x.toFixed(1)} ${previous.toFixed(1)} L ${x.toFixed(1)} ${y.toFixed(1)}`;
    }
    previous = y;
  }

  const [, lastY] = at(points[points.length - 1]);
  path += ` L ${width - 1} ${lastY.toFixed(1)}`;

  const figure = document.createElement("figure");
  figure.className = "chart";

  const caption = document.createElement("figcaption");
  const name = document.createElement("span");
  name.className = "chart-name";
  name.textContent = `${last.label} ${last.direction === "max" ? "\u2197" : "\u2198"}`;
  const value = document.createElement("strong");
  value.textContent = scoreValue(last);
  caption.append(name, value);

  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
  svg.setAttribute("preserveAspectRatio", "none");
  svg.setAttribute("role", "img");
  svg.setAttribute("aria-label", `${last.label}: ${scoreValue(last)}`);

  const line = document.createElementNS("http://www.w3.org/2000/svg", "path");
  line.setAttribute("d", path);
  line.setAttribute("class", "chart-line");
  svg.append(line);

  figure.append(caption, svg);

  return figure;
}

// ---------- the worker

function startWorker() {
  ready = false;
  worker = new Worker("worker.js");
  worker.onmessage = onMessage;
  worker.onerror = (event) => {
    event.preventDefault();
    setStatus("loadFailed", event.message || "worker");
  };
  updateButtons();
}

function onMessage(event) {
  const message = event.data;

  switch (message.type) {
    case "ready":
      ready = true;
      showRelease(message.release);
      if (status.key === "loading") {
        setStatus("idle");
      }
      updateButtons();
      break;
    case "failed":
      setStatus("loadFailed", message.message);
      break;
    case "line":
      onLine(message.line);
      break;
    case "best":
      best = { text: message.text, plan: message.plan, table: message.table, page: message.page, rest: "" };
      showSchedule(best);
      break;
    case "done":
      finish(message.result);
      if (message.result.ended) { // the planner is gone: a new one for the next run
        worker.terminate();
        startWorker();
      }
      break;
    default:
  }
}

// showRelease writes the version of the planner in the footer and links it
// to its release notes: a visitor who only ever uses the demo sees there
// that it has moved. An old browser that fails to load the planner shows
// nothing rather than a wrong version.
function showRelease(text) {
  const box = $("release");
  if (!box || !text) {
    return;
  }

  const tag = text.split(" ")[0]; // v0.12.0 "Columbo" 🕵️ → v0.12.0
  box.textContent = "";

  const link = document.createElement("a");
  link.href = `https://github.com/FrederickFrance/igiveyouarendezvous/releases/tag/${tag}`;
  link.textContent = text;
  box.append(link);
  box.hidden = false;
}

// onLine handles a line printed on the standard error output: a progress
// line ("   4.7 s  priority 1 56, meetings 96, ...") or a note.
function onLine(line) {
  if (line.startsWith("{")) {
    try {
      const report = JSON.parse(line);

      // A line without scores is no report of the progress (a history
      // made again, with a profile that asks for it): nothing to draw.
      if (Array.isArray(report.scores)) {
        onProgress(report);
      }

      return;
    } catch {
      // not a report after all: shown as a note below
    }
  }

  const progress = /^\s*\d+(?:\.\d+)?\s+s\s{2}(.*)$/.exec(line);
  if (progress) {
    progressText = progress[1].split(", ").slice(0, 3).join(", ");
    renderStatus();
    return;
  }
  if (line.trim() !== "") {
    addNote(line);
  }
}

// ---------- planning

function plan() {
  if (!ready || running) {
    return;
  }

  clearResult();
  running = true;
  progressText = "";
  curve = [];
  drawing = 0;
  ranFor = 0;
  renderCharts();
  startedAt = performance.now();

  const limit = Number($("time-limit").value);
  const patience = Math.min(30, Math.max(5, Math.round(limit / 6)));
  // The table separates its columns as a spreadsheet of the language expects:
  // Excel in French reads semicolons.
  const args = ["-timeout", `${limit}s`, "-patience", `${patience}s`, "-progress-json", "-out", "plan.json"];
  const several = Number($("different").value);

  if (several > 1) { // the plans only: the one chosen makes the rest
    args.push("-different", String(several));
  } else {
    args.push("-rest", "rest.yaml", "-csv", "schedule.csv", "-csv-separator", lang === "fr" ? ";" : ",",
      "-page", "schedule.html", "-page-lang", lang, "-ics", "schedule.ics");
  }

  if (chosen.length > 0) {
    args.push("-objectives", chosen.join(","));
  }

  if ($("show-scores").checked && several === 1) { // the scores are the candidates' own: shown when asked only
    args.push("-show-scores", "both");
  }

  if ($("from").value) {
    args.push("-from", $("from").value);
  }
  if ($("to").value) {
    args.push("-to", $("to").value);
  }

  const inputs = {};
  const start = $("start-plan").value;
  if (start.trim() !== "") {
    inputs["start.plan"] = start;
    args.push("-start", "start.plan");
    if ($("fix-all").checked) {
      args.push("-fix-all");
    }
  }
  if ($("not-before").value) {
    args.push("-not-before", $("not-before").value);
  }

  worker.postMessage({ problem: $("problem").value, args, inputs });

  ticker = setInterval(renderStatus, 500);
  setStatus("searching");
  updateButtons();
}

// late sets the day of the last schedule again after a delay, with the
// program's own -late.
function late() {
  const args = ["-late", $("late-by").value || "0"];
  if ($("late-for").value.trim() !== "") {
    args.push("-late-for", $("late-for").value);
  }
  if ($("late-now").value) {
    args.push("-now", $("late-now").value.replace("T", " "));
  }

  setAgain(args, "lateOut");
}

// away gives the appointments of those who do not come to their stand-ins,
// with the program's own -away.
function away() {
  const names = $("away-who").value.split(",").filter((name) => name.trim() !== "");
  if (names.length === 0) {
    showError(t("awayNobody"));
    return;
  }

  const args = names.flatMap((name) => ["-away", name.trim()]);
  if ($("away-on").value) {
    args.push("-away-on", $("away-on").value);
  }

  setAgain(args, "awayOut");
}

// ifAway tells what the absence of each recruiter would do, and changes
// nothing: it is read like a check.
function ifAway() {
  setAgain(["-if-away"], "");
}

// why tells what would be enough to receive a candidate who is not, and
// changes nothing either.
function why() {
  const name = $("why-who").value.trim();
  if (name === "") {
    showError(t("whyNobody"));
    return;
  }

  setAgain(["-why", name, "-timeout", "20s"], "");
}

// setAgain runs the program on the last schedule, or the plan pasted, without
// a search. lost is the note when some appointments are; "" for a question,
// which leaves the schedule as it is.
function setAgain(what, lost) {
  if (!ready || running) {
    return;
  }

  const start = $("start-plan").value.trim() !== "" ? $("start-plan").value : lastPlan;
  if (start === "") {
    showError(t("lateNothing"));
    return;
  }

  const args = ["-start", "start.plan", ...what];

  if (lost === "") {
    $("error").hidden = true;
    $("notes").replaceChildren();
    $("notes").hidden = true;
    asking = true;
  } else {
    clearResult();
    postponing = lost;
    progressText = "";
    curve = [];
    ranFor = 0;
    renderCharts();
    startedAt = performance.now();
    args.push("-out", "plan.json", "-csv", "schedule.csv", "-csv-separator", lang === "fr" ? ";" : ",",
      "-page", "schedule.html", "-page-lang", lang, "-ics", "schedule.ics");
  }

  running = true;

  if ($("from").value) {
    args.push("-from", $("from").value);
  }
  if ($("to").value) {
    args.push("-to", $("to").value);
  }

  worker.postMessage({ problem: $("problem").value, args, inputs: { "start.plan": start } });

  setStatus("checking");
  updateButtons();
}

// check runs the program's own -check: it reads the file, counts what it
// holds and names what looks like a slip of the pen, without planning
// anything. It is the same flag the command takes, so the page and the
// command can never disagree on what counts as suspect.
function check() {
  if (!ready || running) {
    return;
  }

  clearResult();
  clearSchedule();
  running = true;
  checking = true;
  curve = [];
  ranFor = 0;
  renderCharts();

  worker.postMessage({ problem: $("problem").value, args: ["-check"], inputs: {} });

  setStatus("checking");
  updateButtons();
}

function finishCheck(result) {
  const asked = asking;
  running = false;
  checking = false;
  asking = false;

  if (result.error) { // the file does not hold together: that is an error
    showError(result.error);
    setStatus("idle");
    updateButtons();

    return;
  }

  $("output").textContent = result.output;
  $("output").classList.add("prose");
  $("output-box").hidden = false;
  $("output-box").open = true;
  if (!asked) {
    addNote(t(result.doubts ? "checkDoubts" : "checkClean"));
  }
  setStatus("idle");
  updateButtons();
}

function elapsed() {
  return ((performance.now() - startedAt) / 1000).toFixed(0);
}

function finish(result) {
  clearInterval(ticker);

  if (importing) {
    finishImport(result);

    return;
  }

  if (checking || asking) {
    finishCheck(result);

    return;
  }

  running = false;

  // The planner ended on an internal error: the best schedule shown so far
  // is kept, as when the search is stopped, with the error beside it.
  if (result.ended && best) {
    lastPlan = best.plan;
    showError(result.error);
    setStatus("stoppedKept");
    updateButtons();
    return;
  }

  if (result.error) {
    best = null;
    if (!postponing) { // the schedule shown is still the one of the day
      clearSchedule();
    }
    postponing = "";
    showError(result.error);
    setStatus("idle");
    updateButtons();
    return;
  }

  const files = result.files || {};
  const plans = [1, 2, 3, 4].map((n) => files[`plan-${n}.json`]).filter(Boolean);
  lastPlan = files["plan.json"] || plans[0] || "";
  best = { text: result.output, plan: lastPlan, table: files["schedule.csv"] || "", page: files["schedule.html"] || "", ics: files["schedule.ics"] || "", rest: files["rest.yaml"] || "" };
  showSchedule(best);

  renderChoices(plans);
  if (plans.length > 0) {
    addNote(t(plans.length > 1 ? "choiceHelp" : "choiceAlone"));
    $("output-box").open = true;
  }

  if (result.alerts) {
    addNote(t(postponing || "alerts"));
  }
  if (result.alerts || postponing) {
    $("output-box").open = true;
  }
  postponing = "";

  ranFor = (performance.now() - startedAt) / 1000;
  setStatus("done", elapsed());
  renderCharts();
  updateButtons();
}

// renderChoices shows a button for each of several schedules: the one
// clicked is on the board, and is the last schedule from then on.
function renderChoices(plans) {
  const box = $("choices");
  box.hidden = plans.length < 2;
  box.replaceChildren(
    ...plans.map((plan, i) => {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = t("choice", i + 1);
      button.setAttribute("aria-pressed", String(i === 0));
      button.addEventListener("click", () => {
        lastPlan = plan;
        best = { ...best, plan };
        for (const other of box.children) {
          other.setAttribute("aria-pressed", String(other === button));
        }
        renderBoard(plan);
        renderDownloads(best);
      });
      return button;
    }),
  );
}

function stop() {
  if (!running) {
    return;
  }

  worker.terminate(); // the search cannot be told to stop: it is restarted
  running = false;
  checking = false; // or the next search would be shown as a report
  importing = false;
  asking = false;
  postponing = "";
  clearInterval(ticker);

  if (best) {
    lastPlan = best.plan;
    setStatus("stoppedKept");
  } else {
    setStatus("stoppedNothing");
  }

  startWorker();
  updateButtons();
}

// ---------- result

function setStatus(key, ...args) {
  status = { key, args };
  renderStatus();
}

function renderStatus() {
  const element = $("status");
  element.textContent = status.key === "searching" ? t("searching", elapsed(), progressText) : t(status.key, ...status.args);
  element.classList.toggle("is-searching", status.key === "searching");
  element.classList.toggle("is-failed", status.key === "loadFailed");
}

function updateButtons() {
  const button = $("plan");
  button.disabled = !ready && !running;
  button.textContent = running ? t("stop") : t("plan");
  button.classList.toggle("is-stop", running);
  $("use-last").disabled = running || lastPlan === "";
  $("check").disabled = !ready || running;
  $("import-table").disabled = !ready || running;
  $("late").disabled = !ready || running;
  $("away").disabled = !ready || running;
  $("if-away").disabled = !ready || running;
  $("why").disabled = !ready || running;
}

function clearResult() {
  $("error").hidden = true;
  $("notes").replaceChildren();
  $("notes").hidden = true;
  best = null;
}

function clearSchedule() {
  renderChoices([]);
  $("board").replaceChildren();
  $("board-head").hidden = true;
  $("summary").hidden = true;
  $("downloads").hidden = true;
  $("output-box").hidden = true;
}

// errorEditor returns the editor a message is about: the plan to start
// from when it names it (the program puts its file name first, start.plan),
// and the problem otherwise. A line of the plan selected in the problem
// would point at the wrong text altogether.
function errorEditor(message) {
  return message.startsWith("start.plan:") ? $("start-plan") : $("problem");
}

function showError(message) {
  const box = $("error");
  const line = /line (\d+)/.exec(message);

  box.replaceChildren();
  const title = document.createElement("strong");
  title.textContent = t("error");
  // The messages come from the program, which ends none of them with a full
  // stop: without one, the hint below runs into the message and the two read
  // as one broken sentence.
  const text = document.createElement("span");
  text.textContent = /[.!?]$/.test(message) ? ` ${message}` : ` ${message}.`;
  box.append(title, text);

  if (line) {
    const hint = document.createElement("span");
    hint.textContent = ` ${t("errorLine")}`;
    box.append(hint);
    selectLine(errorEditor(message), Number(line[1]));
  }

  box.hidden = false;
}

function addNote(text) {
  const item = document.createElement("li");
  item.textContent = text;
  $("notes").append(item);
  $("notes").hidden = false;
}

// oneOf translates the choices the program names in a list of candidates,
// "one of Ada, Ben or Cleo", within the brackets of each candidate.
function oneOf(text) {
  if (lang !== "fr") {
    return text;
  }
  return text.replace(/one of ([^(),]+(?:, [^(),]+)*) or ([^(),]+)/g, (_, first, last) => `un parmi ${first} et ${last}`);
}

function showSchedule(result) {
  const { text, plan } = result;
  renderBoard(plan);

  // The conclusion of the program, in the language of the page.
  const summary = text
    .split("\n")
    .map((line) => {
      if (line === "All meetings are planned.") {
        return t("allPlanned");
      }
      if (line === "All the meetings that were needed are planned.") {
        return t("allNeeded");
      }
      for (const [key, prefix] of [
        ["planLater", "To plan later:"],
        ["guestsAway", "Guests who are not there:"],
        ["teamsAway", "Optional meetings with a team, not held:"],
        ["membersAway", "Team members who are not there:"],
        ["absent", "Impossible, available at no time of the period:"],
        ["impossible", "Impossible, never free together long enough:"],
        ["far", "Impossible, never free together long enough once the journey from where the day starts, or to where it ends, is counted (starts-at, ends-at):"],
        ["noRoom", "Impossible, no room holds everybody and is free when they are:"],
      ]) {
        if (line.startsWith(prefix)) {
          return `${t(key)}${oneOf(line.slice(prefix.length))}`;
        }
      }
      return "";
    })
    .filter((line) => line !== "")
    .join(" ");
  $("summary").textContent = summary;
  $("summary").hidden = summary === "";

  $("output").textContent = text;
  $("output").classList.remove("prose"); // a schedule keeps its columns
  $("output-box").hidden = false;

  renderDownloads(result);
}

// ---------- the board: one row per recruiter or per candidate, a strip per
// interview (see board.js)

// boardView is how the board is drawn: "recruiters" or "candidates".
let boardView = store.get("igy.board") === "candidates" ? "candidates" : "recruiters";

function setBoardView(next) {
  boardView = next;
  store.set("igy.board", next);
  if (best) {
    renderBoard(best.plan);
  }
}

function formatDay(date) {
  if (!date) {
    return t("oneDay");
  }
  const day = new Date(`${date}T00:00:00`);
  return new Intl.DateTimeFormat(lang, { weekday: "long", day: "numeric", month: "long", year: "numeric" }).format(day);
}

function renderBoard(planText) {
  const board = $("board");
  board.replaceChildren();

  let plan;
  try {
    plan = JSON.parse(planText);
  } catch {
    return;
  }

  const days = boardDays(plan, boardView);

  for (const button of document.querySelectorAll("[data-view]")) {
    button.setAttribute("aria-pressed", String(button.dataset.view === boardView));
  }
  $("legend").textContent = t(boardView === "candidates" ? "legendCandidates" : "legend");
  $("board-head").hidden = days.length === 0;

  // By candidate, the colours of the people, whose names a short strip cuts.
  const key = $("key");
  key.replaceChildren(
    ...boardPeople(plan).map(({ name, colour }) => {
      const item = document.createElement("li");
      item.style.setProperty("--strip", `var(--candidate-${colour})`);
      item.textContent = name;
      return item;
    }),
  );
  key.hidden = boardView !== "candidates" || days.length === 0;

  if (days.length === 0) {
    const empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = t("empty");
    board.append(empty);
    return;
  }

  for (const day of days) {
    board.append(renderDay(day));
  }
}

function renderDay({ date, from, to, rows }) {
  const section = document.createElement("section");
  section.className = "day";

  const heading = document.createElement("h3");
  heading.textContent = formatDay(date);
  section.append(heading);

  const span = to - from;
  const position = (m) => `${((m - from) / span) * 100}%`;

  const grid = document.createElement("div");
  grid.className = "day-grid";
  grid.style.setProperty("--hours", String(span / 60));

  const scale = document.createElement("div");
  scale.className = "scale";
  scale.setAttribute("aria-hidden", "true");
  for (let m = from; m <= to; m += 60) {
    const tick = document.createElement("span");
    tick.style.left = position(m);
    tick.textContent = clockText(m);
    scale.append(tick);
  }
  grid.append(document.createElement("span"), scale);

  for (const row of rows) {
    const name = document.createElement("div");
    name.className = "person";
    name.textContent = row.name;

    const track = document.createElement("div");
    track.className = "track";

    for (const s of row.strips) {
      const strip = document.createElement("div");
      strip.className = s.fixed ? "strip is-fixed" : "strip";
      strip.style.left = position(s.start);
      strip.style.width = `${((s.end - s.start) / span) * 100}%`;
      strip.style.setProperty("--strip", `var(--candidate-${s.colour})`);
      strip.textContent = s.label;
      strip.title = s.title;
      track.append(strip);
    }

    grid.append(name, track);
  }

  const scroller = document.createElement("div");
  scroller.className = "day-scroll";
  scroller.append(grid);
  section.append(scroller);

  return section;
}

// ---------- downloads

function renderDownloads({ text, plan, table, page, ics, rest }) {
  for (const url of downloadURLs) {
    URL.revokeObjectURL(url);
  }
  downloadURLs = [];

  const box = $("downloads");
  box.replaceChildren();

  const label = document.createElement("span");
  label.textContent = t("downloadsLabel");
  box.append(label);

  const files = [
    ["dlSchedule", "schedule.txt", text, "text/plain"],
    ["dlPage", "schedule.html", page, "text/html"],
    ["dlTable", "schedule.csv", table, "text/csv"],
    ["dlCalendar", "schedule.ics", ics, "text/calendar"],
    ["dlPlan", "plan.json", plan, "application/json"],
    ["dlRest", "rest.yaml", rest, "text/yaml"],
    ["dlProblem", "problem.yaml", $("problem").value, "text/yaml"],
  ];

  for (const [key, name, content, type] of files) {
    if (!content) {
      continue;
    }
    const url = URL.createObjectURL(new Blob([content], { type: `${type};charset=utf-8` }));
    downloadURLs.push(url);

    const link = document.createElement("a");
    link.href = url;
    if (key === "dlPage") { // to read, choose whose page it is, and print: opened beside the demo
      link.target = "_blank";
      link.rel = "noopener";
    } else {
      link.download = name;
    }
    link.textContent = t(key);
    box.append(link);
  }

  box.hidden = false;
}

// ---------- start plan

async function importPlan(input) {
  const [file] = input.files;
  if (!file) {
    return;
  }
  try {
    $("start-plan").value = await file.text();
  } catch {
    showError(t("importFailed"));
  }
  input.value = "";
}

// ---------- a table of people

// importTable runs the program's own -import on the file of the page: the
// page and the command read a table the same way.
async function importTable(input) {
  const [file] = input.files;
  if (!file || !ready || running) {
    return;
  }

  let table;
  try {
    table = tableText(new Uint8Array(await file.arrayBuffer()));
  } catch {
    showError(t("importFailed"));
    return;
  } finally {
    input.value = "";
  }

  clearResult();
  clearSchedule();
  running = true;
  importing = true;
  curve = [];
  ranFor = 0;
  renderCharts();

  const args = ["-import", "table.csv", "-into", "problem.yaml"];
  if ($("table-dates").value) {
    args.push("-import-dates", $("table-dates").value);
  }
  args.push("-");

  worker.postMessage({ problem: $("problem").value, args, inputs: { "table.csv": table } });

  setStatus("checking");
  updateButtons();
}

// tableText decodes a table as the program does: Excel does not always write
// UTF-8.
function tableText(bytes) {
  if (bytes[0] === 0xff && bytes[1] === 0xfe) {
    return new TextDecoder("utf-16le").decode(bytes);
  }
  if (bytes[0] === 0xfe && bytes[1] === 0xff) {
    return new TextDecoder("utf-16be").decode(bytes);
  }
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder("windows-1252").decode(bytes);
  }
}

function finishImport(result) {
  running = false;
  importing = false;
  setStatus("idle");
  updateButtons();

  const written = (result.files || {})["problem.yaml"];
  if (result.error || !written) {
    showError(result.error || t("importFailed"));

    return;
  }

  $("problem").value = written;
  store.set("igy.problem", written);

  // What the program understood of the table, without the commands it tells
  // to type next.
  $("output").textContent = result.output.split("\n\n")[0];
  $("output").classList.add("prose");
  $("output-box").hidden = false;
  $("output-box").open = true;
  addNote(t("tableDone"));
}

// ---------- the link of a case: the problem, compressed, after the #, which
// the browser never sends to the server

const linkVersion = "v1.";
const maxLinkData = 200_000; // characters after the #
const maxCaseSize = 2_000_000; // bytes, once inflated

function toBase64URL(bytes) {
  let binary = "";
  for (let i = 0; i < bytes.length; i += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  }
  return btoa(binary).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}

function fromBase64URL(text) {
  const binary = atob(text.replaceAll("-", "+").replaceAll("_", "/"));
  return Uint8Array.from(binary, (c) => c.charCodeAt(0));
}

async function encodeCase() {
  const data = JSON.stringify({ problem: $("problem").value, from: $("from").value, to: $("to").value });
  const stream = new Blob([data]).stream().pipeThrough(new CompressionStream("deflate-raw"));
  return linkVersion + toBase64URL(new Uint8Array(await new Response(stream).arrayBuffer()));
}

// decodeCase reads a case, refusing what would inflate beyond maxCaseSize.
async function decodeCase(text) {
  if (!text.startsWith(linkVersion) || text.length > maxLinkData) {
    throw new Error("not a case");
  }
  const reader = new Blob([fromBase64URL(text.slice(linkVersion.length))])
    .stream()
    .pipeThrough(new DecompressionStream("deflate-raw"))
    .getReader();
  const chunks = [];
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      break;
    }
    size += value.length;
    if (size > maxCaseSize) {
      await reader.cancel();
      throw new Error("too large");
    }
    chunks.push(value);
  }
  const data = JSON.parse(await new Blob(chunks).text());
  if (typeof data.problem !== "string") {
    throw new Error("no problem");
  }
  const date = (value) => (typeof value === "string" && /^\d{4}-\d{2}-\d{2}$/.test(value) ? value : "");
  return { problem: data.problem, from: date(data.from), to: date(data.to) };
}

function showContactStatus(key) {
  $("contact-status").textContent = t(key);
  $("contact-status").hidden = false;
}

async function copyCaseLink() {
  let url;
  try {
    url = `${location.origin}${location.pathname}#${await encodeCase()}`;
  } catch {
    showContactStatus("linkFailed");
    return;
  }

  const field = $("case-link");
  field.value = url;
  field.hidden = false;

  let copied = false;
  try {
    await navigator.clipboard.writeText(url);
    copied = true;
  } catch {
    field.select(); // the clipboard is refused: the link is there to copy
  }
  showContactStatus(copied ? "linkCopied" : "linkShown");
  if (url.length > 8000) {
    $("contact-status").textContent += ` ${t("linkLong")}`;
  }
}

function downloadProblem() {
  const url = URL.createObjectURL(new Blob([$("problem").value], { type: "text/yaml;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = "problem.yaml";
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

// loadCaseFromLink puts the case of the link in the editor, then removes it
// from the address, so that a reload keeps the edits; false without a
// readable case.
async function loadCaseFromLink() {
  const hash = location.hash.slice(1);
  if (!hash.startsWith(linkVersion)) {
    return false;
  }
  history.replaceState(null, "", `${location.pathname}${location.search}`);

  try {
    const found = await decodeCase(hash);
    $("problem").value = found.problem;
    $("from").value = found.from;
    $("to").value = found.to;
    loadedExample = "";
    currentExample = "";
    store.set("igy.problem", found.problem);
    store.set("igy.example", "");
    renderExamples();
    addNote(t("linkLoaded"));
    return true;
  } catch {
    addNote(t("linkBroken")); // the draft, or an example, instead
    return false;
  }
}

// ---------- start

document.addEventListener("DOMContentLoaded", async () => {
  for (const button of document.querySelectorAll("[data-lang]")) {
    button.addEventListener("click", () => setLanguage(button.dataset.lang));
  }
  for (const button of document.querySelectorAll("[data-view]")) {
    button.addEventListener("click", () => setBoardView(button.dataset.view));
  }

  const editor = $("problem");
  setupEditor(editor);
  setupEditor($("start-plan"));

  let saving = 0;
  editor.addEventListener("input", () => {
    clearTimeout(saving);
    saving = setTimeout(() => store.set("igy.problem", editor.value), 400);
  });

  $("plan").addEventListener("click", () => (running ? stop() : plan()));
  $("check").addEventListener("click", check);
  $("late").addEventListener("click", late);
  $("away").addEventListener("click", away);
  $("if-away").addEventListener("click", ifAway);
  $("why").addEventListener("click", why);
  $("use-last").addEventListener("click", () => {
    $("start-plan").value = lastPlan;
  });
  $("clear-start").addEventListener("click", () => {
    $("start-plan").value = "";
    $("fix-all").checked = false;
    $("not-before").value = "";
  });
  $("objectives-reset").addEventListener("click", () => setChosen([]));
  $("import-plan").addEventListener("change", (event) => importPlan(event.target));
  $("import-table").addEventListener("change", (event) => importTable(event.target));
  $("copy-link").addEventListener("click", copyCaseLink);
  $("download-problem").addEventListener("click", downloadProblem);

  applyTexts();
  startWorker();

  if (await loadCaseFromLink()) {
    return;
  }

  const draft = store.get("igy.problem");
  if (draft) {
    editor.value = draft;
  } else {
    loadExample(currentExample || examples[0].file);
  }
});
