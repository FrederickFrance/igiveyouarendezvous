# igiveyouarendezvous

[![CI](https://github.com/FrederickFrance/igiveyouarendezvous/actions/workflows/ci.yml/badge.svg)](https://github.com/FrederickFrance/igiveyouarendezvous/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/FrederickFrance/igiveyouarendezvous.svg)](https://pkg.go.dev/github.com/FrederickFrance/igiveyouarendezvous)
[![DOI](https://zenodo.org/badge/DOI/10.5281/zenodo.25089508.svg)](https://doi.org/10.5281/zenodo.25089508)

[English](README.md) · **Français** · [Deutsch](README.de.md) · [Italiano](README.it.md) · [ไทย](README.th.md) · [tlhIngan Hol](README.tlh.md) · [Ch'ti](README.pcd.md)

**Vous avez les disponibilités de chacun ; igiveyouarendezvous fait le
planning.** Qui rencontre qui, et quand, pour cinquante candidats et cinq
recruteurs sur une semaine comme pour une journée : le plus de candidats
possible voient tous leurs recruteurs, et le planning revient en tableau pour
un publipostage, ou en plan pour reprendre plus tard. Un sondage comme Doodle
ou Framadate recueille les disponibilités ; ce programme fait le planning qui
vient après.

**[Essayer en ligne](https://frederickfrance.github.io/igiveyouarendezvous/)** : modifiez un exemple et planifiez-le, dans
votre navigateur, sans rien installer. Tout se calcule sur votre ordinateur :
ce que vous tapez n'est envoyé nulle part. Première fois ? Le [mode
d'emploi](GUIDE.fr.md) vous guide, tâche par tâche.

Une commande et une bibliothèque Go, libres (0BSD ou WTFPL).

Chaque candidat doit rencontrer certains recruteurs. Les règles :

- un recruteur reçoit un candidat à la fois, ou plusieurs en une même
  **séance** quand il a une `capacity` ; un candidat peut rencontrer
  plusieurs recruteurs en un seul entretien commun quand ils font partie d'un
  même **groupe commun**, ou une **équipe** comme un seul, avec ceux de ses
  membres qui peuvent venir ;
- un candidat rencontre **tous ses recruteurs dans la période** planifiée
  (une journée, une semaine…), ou aucun ;
- entre deux entretiens d'un candidat, un **écart minimal et maximal** :
  enchaînés par défaut, ou par exemple au moins trois jours d'écart ; deux
  entretiens d'une même journée ne sont jamais de part et d'autre d'une
  **pause** comme le déjeuner ;
- les rencontres d'un candidat peuvent avoir un **ordre** : tel recruteur
  d'abord, puis tel autre, les autres à n'importe quel moment ;
- chacun a des disponibilités, les mêmes chaque jour ou **par date**, et
  chaque recruteur une durée d'entretien ;
- les candidats peuvent avoir une **priorité** : un candidat passe avant
  n'importe quel nombre de candidats de priorité inférieure ;
- entre candidats qui se valent, les **plus urgents** passent d'abord : ceux
  à qui il reste le moins de jours.

Tout est décrit dans un seul **fichier problème**, en YAML ou en JSON. Un
lancement planifie **une période**, d'une première à une dernière date, du
lundi au vendredi par défaut, sans les jours fériés ; les candidats qui ne
tiennent pas sont écrits dans le fichier problème de la période suivante.

Pas seulement des entretiens : les enregistrements d'une émission avec des
invités difficiles à réunir, le programme d'un colloque, des parties de jeu
de rôle… voir [Par usage](#par-usage).

## Premier planning, pas à pas

Sans rien connaître à la programmation ni à la ligne de commande : suivez ces
étapes exactement, dans l'ordre. (Pour simplement essayer, la [démo en
ligne](https://frederickfrance.github.io/igiveyouarendezvous/) n'en demande aucune.)

**1. Récupérer le programme.** Ouvrez la page [Releases](https://github.com/FrederickFrance/igiveyouarendezvous/releases/latest) et
téléchargez le zip de votre ordinateur :

| Votre ordinateur | Le fichier |
|---|---|
| Windows | `igiveyouarendezvous-windows.zip` |
| Mac avec une puce Apple (M1, M2… : menu Pomme > À propos de ce Mac) | `igiveyouarendezvous-mac-apple.zip` |
| Mac avec un processeur Intel | `igiveyouarendezvous-mac-intel.zip` |
| Linux | `igiveyouarendezvous-linux.zip` |

Décompressez-le (sur Mac, double-clic ; sur Windows, clic droit > Extraire
tout). Vous obtenez un dossier avec le programme et un fichier nommé
`problem.yaml`.

**2. Décrire votre journée.** Ouvrez `problem.yaml` avec un éditeur de texte
simple : sur Windows, clic droit > Ouvrir avec > Bloc-notes ; sur Mac, clic
droit > Ouvrir avec > TextEdit. Mettez les noms de vos recruteurs et de vos
candidats à la place de ceux de l'exemple ; sous chaque candidat, `meet:`
liste les recruteurs qu'il doit rencontrer, entre crochets et séparés par des
virgules. Trois règles : gardez les espaces en début de ligne exactement
comme ils sont (deux espaces, jamais la touche Tab) ; écrivez chaque nom de
la même façon partout ; laissez les deux-points. Enregistrez.

```yaml
day: 09:00-17:00
breaks: 12:00-13:30
duration: 1h

recruiters:
  Alice:
  Bob:

candidates:
  David:
    meet: [Alice, Bob]
  Emma:
    meet: [Bob]
```

**3. Ouvrir un terminal dans le dossier.**
- Windows : ouvrez le dossier, cliquez dans la barre d'adresse en haut, tapez
  `cmd`, appuyez sur Entrée. Une fenêtre noire s'ouvre.
- Mac : ouvrez l'application Terminal (Applications > Utilitaires), tapez
  `cd ` (avec un espace), faites glisser le dossier dans la fenêtre, appuyez
  sur Entrée.
- Linux : clic droit dans le dossier > Ouvrir dans un terminal.

**4. Lancer le calcul.** Tapez cette ligne, puis appuyez sur Entrée :
- Windows : `igiveyouarendezvous problem.yaml`
- Mac et Linux : `./igiveyouarendezvous problem.yaml`

En moins d'une minute, le planning s'affiche : qui rencontre qui, et à quelle
heure. Sur Mac, la première fois, le système bloque le programme qu'il ne
connaît pas : ouvrez Réglages Système > Confidentialité et sécurité, cliquez
sur « Ouvrir quand même » en bas, puis retapez la ligne. (Windows peut aussi
prévenir : Informations complémentaires > Exécuter quand même.)

**5. Garder le résultat.** Pour l'avoir dans un fichier plutôt qu'à l'écran,
tapez `igiveyouarendezvous problem.yaml > planning.txt` (Mac et Linux : avec
`./` devant), puis ouvrez `planning.txt` comme à l'étape 2.

**6. Le lendemain.** Pour les personnes qui n'ont pas pu passer, tapez
`igiveyouarendezvous -rest demain.yaml problem.yaml` (Mac et Linux : avec
`./` devant). Le programme écrit aussi `demain.yaml` : le même fichier, avec
seulement les candidats restants. Complétez-le si besoin, et utilisez-le le
lendemain à la place de `problem.yaml`. (Pour planifier toute une semaine
d'un coup, voyez `from` et `to` dans `example-full.yaml`.)

**En cas d'erreur**, le programme indique la ligne du fichier en cause :
vérifiez les espaces en début de ligne, les deux-points, et que les noms sont
écrits comme sous `recruiters`. L'exemple complet et commenté,
`example-full.yaml`, montre tout le reste : disponibilités par personne et
par date, priorités, entretiens communs… `example-panel.yaml` planifie une
commission de recrutement, et les autres fichiers `example-….yaml` autre
chose que des entretiens : une émission, un colloque, des parties de jeu de
rôle. **Le dossier `exemples-fr` les contient tous en français**, avec des
commentaires et des noms en français (les clés, elles, restent en anglais) :
`exemples-fr/simple.yaml` est la version française de `problem.yaml`.

## Installation

Go 1.27.5 ou plus récent, sans dépendance C :

```sh
go install github.com/FrederickFrance/igiveyouarendezvous/cmd/igiveyouarendezvous@latest
```

## Fonctionnement

Une recherche locale en Go pur : le planning s'améliore tant qu'elle tourne.
Elle est optimale sur le premier objectif dans tous les cas de test, et
proche sur les autres (voir [Qualité](#qualité-de-la-recherche-locale)).

Elle part d'un planning glouton, construit en une milliseconde par ajouts
successifs : les candidats de plus haute priorité d'abord et, à priorité
égale, les plus urgents, puis ceux qui ont le moins de rencontres (au hasard
entre égaux), chacun à
la première place trouvée. Elle repasse une fois sur ce planning : chaque
candidat, dans le même ordre, est retiré et remis à sa meilleure place, les
autres ne bougeant pas, et chaque candidat laissé de côté est retenté à sa
meilleure place ; un changement est gardé quand le planning n'est pas pire
(sauf quand un recruteur reçoit plusieurs candidats à la fois). Puis elle enchaîne des mouvements « détruire et
reconstruire » : elle retire quelques candidats (au hasard, ceux qui
partagent un recruteur, ceux d'une plage horaire, ceux qui pourraient mieux
faire…) et les replace au mieux, en essayant les regroupements et les ordres
possibles de leurs entretiens. De temps en temps, elle fait d'abord entrer
de force un candidat laissé de côté et sort ceux qui gênent, pour les
replacer ensuite : le candidat va là où il était la dernière fois, si les
salles et l'ordre entre candidats le permettent encore, sinon à la
meilleure place comme si les recruteurs étaient libres. Quand les candidats
replacés enfreignent une règle qui porte sur plusieurs candidats
(`break-spread`, un invité `continuous`), les derniers replacés sont
ressortis jusqu'à ce qu'elle tienne, au lieu de jeter tout le mouvement. Un
mouvement est accepté quand le nouveau
planning n'est pas pire que le courant, ou que celui d'il y a un
certain nombre de mouvements (*late acceptance hill climbing*) : 3 % de ceux
que fera la recherche, entre 100 et 1 000. Accepter de temps en temps un
planning un peu moins bon sort la recherche des impasses. Un mouvement qui a
dû ressortir des candidats n'est accepté qu'au premier titre. Quelques fois
en chemin, la recherche revient au meilleur planning qu'elle a trouvé et
oublie ce qui précédait, pour chercher autour (`go-back`, parmi les réglages
des profils). À partir de là, une fois ce planning au mieux possible sur le
premier objectif — tout le monde reçu, par exemple —, un mouvement est accepté
d'après sa distance au meilleur planning, une distance qui diminue jusqu'à
rien au fil de la recherche (`deviation`).

Il y a deux autres sortes de mouvements. Un re-horodatage prend une journée
entière, garde qui rencontre qui et resserre les entretiens autant que
possible. Une onde retire un entretien d'un candidat, écarte ses autres
entretiens de la journée et le replace là où le planning est le meilleur,
même si le candidat doit alors attendre : une demi-heure d'attente pour un
candidat permet parfois aux entretiens d'un recruteur de s'enchaîner. La
recherche choisit seule entre les trois sortes : elle donne plus de
mouvements à celle qui a récemment le plus amélioré le planning pour le
travail fourni. Ce travail est compté, jamais chronométré : avec
`-iterations`, la même graine donne le même planning sur toutes les machines
(avec une limite de temps seule, chaque machine va aussi loin qu'elle peut).
Avec `-exact`,
certains mouvements prennent aussi la journée d'un recruteur qui a un trou et
replacent ses entretiens là où ils laissent le moins de trous possible, pour
lui et pour tous ceux qu'il rencontre : sur des journées de rencontres d'un
créneau, comme dans un forum d'affaires, ce placement est calculé et non
essayé. Un mouvement sur dix (`-kempe`) échange deux heures du planning
le long d'une chaîne d'entretiens, chacun partageant quelqu'un avec le
suivant : seuls les bouts de la chaîne changent d'heure, ce qui déplace une
attente d'un bout à l'autre, ou en ferme deux d'un coup, là où déplacer un
seul entretien ouvrirait une attente pour chacune qu'il ferme. Quatre
mouvements sur cinq sont de tels échanges quand chaque rencontre réunit deux
recruteurs à la fois, toutes de même durée et le même jour, comme dans un
forum d'affaires : leur donner des heures, c'est colorier les arêtes d'un
graphe, où deux couleurs ne forment que des chemins et des cycles. Mais ils
changent l'heure des rencontres tenues et n'en font entrer aucune : cela
attend que les objectifs qui ne regardent que qui est reçu, placés avant le
premier qui regarde les heures, soient prouvés au mieux (tout le monde reçu,
par exemple). D'où viennent ces méthodes : [Références](#références). La
commande lance une recherche par cœur.

Elle s'arrête après `-timeout`, après `-patience` sans amélioration, ou dès
que tous les objectifs sont prouvés les meilleurs possibles : chacun atteint
une borne qu'aucun planning ne franchit. Ce sont tout le monde servi, ou
autant que les heures des recruteurs le permettent, les parts et les charges, et, une fois ces rencontres fixées, ce qu'elles
prennent au moins : le nombre d'entretiens, le temps de présence des
recruteurs, pause déjeuner comprise quand leurs entretiens ne tiennent pas
d'un seul côté, les jours et les demi-journées où ils viennent, leurs trous,
la fin de la journée. La ligne de l'objectif dit alors `proven optimal`.
Ailleurs, comme pour l'attente des candidats, rien n'est prouvé, même quand
le planning est le meilleur.

Plus elle tourne, mieux c'est : sur le cas de test le plus dur, 10 minutes
avec une patience de 3 minutes donnent 110 rencontres pour un optimum de 111,
contre 103 avec les réglages par défaut (voir
[Qualité](#qualité-de-la-recherche-locale)).

## Utilisation

```sh
igiveyouarendezvous -rest semaine2.yaml example/problem.yaml   # la semaine du fichier
igiveyouarendezvous -from 2026-11-16 -to 2026-11-20 -rest semaine3.yaml semaine2.yaml
igiveyouarendezvous -date 2026-11-23 semaine3.yaml             # un seul jour
```

| Option | Sens |
|---|---|
| `-from 2026-11-16` | premier jour de la période à planifier, à la place de `from` dans le fichier |
| `-to 2026-11-20` | dernier jour, inclus, à la place de `to` dans le fichier (par défaut : le premier jour) |
| `-date 2026-11-23` | un seul jour : `-from` et `-to` à la fois |
| `-not-before 2026-11-18` | pour replanifier en cours de période : rien de nouveau avant cette date (voir plus bas) |
| `-rest suite.yaml` | écrit le fichier problème de la période suivante : le même, sans les candidats servis |
| `-objectives a,b,c` | objectifs par priorité, à la place de ceux du fichier problème |
| `-out plan.yaml` | écrit aussi le planning dans un fichier plan, pour reprendre avec `-start` |
| `-csv planning.csv` | écrit aussi le planning en tableau, une ligne par entretien (date, début, fin, candidat, recruteurs, figé), pour Excel ou un publipostage des convocations |
| `-page planning.html` | écrit aussi le planning jour par jour, en une page à lire sur un téléphone, à imprimer ou à enregistrer en PDF depuis le navigateur (voir plus bas) |
| `-page-for "Anne"` | avec `-page` : la page d'une seule personne, recruteur ou candidat, pour la lui envoyer |
| `-page-title "Trois jours à la mer"` | avec `-page` : son titre (par défaut : `Schedule`, ou `Planning` en français) |
| `-page-lang fr` | avec `-page` : la langue de ses mots, `en` (par défaut) ou `fr` |
| `-ics agendas` | écrit aussi les rendez-vous en agendas, à importer dans Outlook, Google Agenda, un téléphone… : un fichier par personne dans ce dossier ; `-ics tous.ics` : ceux de tout le monde en un seul (voir plus bas) |
| `-import reponses.csv` | ne planifie rien : met les personnes de ce tableau, venu d'un tableur, d'un formulaire ou d'un sondage de dates, dans le fichier problème (voir [À partir d'un tableau](#à-partir-dun-tableau)) |
| `-into probleme.yaml` | avec `-import` : le fichier problème à écrire, jamais un fichier qui existe déjà |
| `-import-dates dmy` | avec `-import` : comment se lisent les dates du tableau, `dmy` (02/11 est en novembre) ou `mdy` (en février), quand il ne le dit pas |
| `-csv-separator ";"` | le séparateur du tableau : `,` (par défaut), `;` (ce qu'attend Excel en français) ou `tab` |
| `-show-scores screen` | montre les notes que les candidats donnent à ce qu'ils obtiennent (`choose`) : `screen` (à l'écran), `csv` (une colonne du tableau de `-csv`) ou `both` (les deux) ; aucune par défaut, elles appartiennent aux candidats |
| `-different 3` | trois plannings au choix, de 2 à 6 : autant de monde servi dans chacun, à d'autres heures (voir [plus bas](#suivre-arrêter-et-reprendre)) |
| `-start plan.yaml` | part de ce planning au lieu de partir de zéro (voir plus bas) |
| `-call-back 0-3` | avec `-start` : ce que vaut le rappel de candidats, de personne à trois ; `-call-back 2` : un planning avec deux au plus (voir [plus bas](#suivre-arrêter-et-reprendre)) |
| `-late 20m` | avec `-start`, le jour même : on est en retard ; la suite de la journée attend le moins possible, et le programme dit les nouvelles heures (voir [plus bas](#suivre-arrêter-et-reprendre)) |
| `-late-for "Ada"` | avec `-late` : qui est en retard, recruteur ou candidat (par défaut : tout le monde) |
| `-now 10:20` | avec `-late` : l'heure qu'il est, `10:20` ou `"2026-11-03 10:20"` (par défaut : l'horloge de l'ordinateur) |
| `-away "Ada"` | avec `-start` : Ada ne vient pas ; ceux qui peuvent la remplacer (`stand-ins`) tiennent ses rendez-vous aux heures annoncées (voir [plus bas](#suivre-arrêter-et-reprendre)). Une fois par absent |
| `-away-on 2026-11-03` | avec `-away` : quand ils sont absents, un jour ou `"2026-11-03 10:20-18:00"` (par défaut : toute la période) |
| `-if-away` | avec `-start` : pour chaque recruteur, combien de ses rendez-vous seraient tenus quand même s'il ne venait pas, et par qui |
| `-why "Zoe"` | avec `-start` : pourquoi ce candidat n'est pas reçu, et ce qui suffirait pour qu'il le soit, le plus petit changement d'abord (voir [plus bas](#suivre-arrêter-et-reprendre)). Une fois par candidat |
| `-fix-all` | avec `-start` : tous les candidats du fichier sont figés |
| `-timeout 1m` | temps de calcul maximal |
| `-patience 30s` | arrêt après ce temps sans amélioration (`0` : jusqu'au timeout) |
| `-progress` | affiche chaque amélioration |
| `-progress-json` | affiche chaque amélioration en un objet JSON par ligne, pour un programme |
| `-workers N` | recherches lancées en parallèle, au moins 1 (par défaut : le nombre de cœurs) |
| `-seed N` | graine aléatoire |
| `-iterations N` | nombre maximal de mouvements de chaque recherche (0 : sans limite) |
| `-retime S` | pour les mesures : la part des mouvements qui re-horodatent une journée entière, de `0` à `1` ; la recherche choisit quand il est omis |
| `-exact S` | pour les mesures, expérimental : la part des mouvements qui re-horodatent la journée d'un recruteur au moins de trous possible, de `0` (par défaut : jamais) à `1` |
| `-kempe S` | pour les mesures : la part des mouvements qui échangent deux heures du planning le long d'une chaîne d'entretiens de même durée, de `0` à `1` (par défaut `0.1`, et `0.8` pour des rencontres de deux recruteurs à la fois, de même durée, le même jour, une fois prouvés les objectifs de tête qui portent sur qui est reçu ; `0` : jamais) |
| `-cut-from N` | pour les mesures : le nombre d'entretiens qu'il faut à un candidat pour les mouvements qui coupent un morceau de son planning (son début, sa fin, ou autour du premier ou du dernier entretien de la journée d'un recruteur) et le reconstruisent (par défaut `8` ; `0` : jamais) |
| `-moves` | pour les mesures : une fois la recherche finie, affiche ce qu'a fait chaque sorte de mouvement (voir plus bas) |
| `-move-profile default` | pour les mesures : le profil des mouvements intégré (voir plus bas) |
| `-move-profile-file f.yaml` | pour les mesures : un profil des mouvements dans un fichier, YAML ou JSON (voir plus bas) |
| `-cpuprofile cpu.prof` | écrit un profil processeur de l'exécution, pour `go tool pprof` (voir [Développement](#développement)) ; pas dans la démo |
| `-memprofile mem.prof` | écrit un profil de la mémoire allouée pendant l'exécution, pour `go tool pprof` ; pas dans la démo |
| `-list-objectives` | liste les objectifs |

Les fichiers nommés `.json` sont écrits en JSON, les autres en YAML ; les deux
formats sont lus quel que soit le nom. Sans nom de fichier (ou avec `-`), le
problème est lu sur l'entrée standard.

La commande sort avec le code 0 quand tout va bien, 2 quand des rendez-vous
figés ne tiennent plus (voir plus bas), 130 quand Ctrl+C l'arrête (le meilleur
planning trouvé est tout de même affiché et écrit), et 1 en cas d'erreur.

La commande affiche le planning par heure (avec les dates, sur plusieurs
jours), l'agenda de chaque recruteur jour par jour, la valeur atteinte sur
chaque objectif et les rencontres restantes. Elle signale aussi les
rencontres **impossibles** : les personnes disponibles à aucun moment de la
période, puis les candidats et recruteurs jamais libres ensemble assez
longtemps. Elles restent dans le fichier problème de la
période suivante et reviendront à chaque fois tant que les disponibilités ne
changent pas.

**Une page à lire ou à imprimer.** `-page planning.html` écrit le planning
jour par jour : les heures, ce qui se tient, avec qui et où, puis ce qui
n'est pas planifié. C'est un seul fichier qui ne charge rien : il s'ouvre
sur un téléphone sans réseau, et le navigateur l'imprime ou l'enregistre en
PDF. Une liste, en haut, donne la page de chaque personne, recruteur ou
candidat. La page d'une personne dit aussi les trajets (`travel`) et le
temps libre, à partir d'une demi-heure, entre deux de ses rendez-vous d'un
même jour (pause déjeuner comprise) ; celle de tout le monde aussi quand quelqu'un est de tous les
rendez-vous, comme les voyageurs d'un séjour. Les trajets depuis `starts-at`
et jusqu'à `ends-at` n'y sont pas, ni les notes. La page de tout le monde
contient les rendez-vous de tous, quelle que soit celle qui est affichée :
pour envoyer la sienne à quelqu'un, et rien de celles des autres,
écrivez-la seule avec `-page-for "Anne"`. Elle nomme les personnes qu'Anne
rencontre ou devait rencontrer, et personne d'autre. `-page-lang fr` la met en français.

**Des agendas à envoyer.** `-ics agendas` écrit un fichier par recruteur et
par candidat qui a un rendez-vous, `Anne.ics` : ses rendez-vous à lui, qui il
rencontre et où, et rien de ceux des autres. Ouvert ou importé, il remplit son
agenda. Les heures sont celles de la pendule, sans fuseau horaire : un agenda
les montre telles qu'elles sont écrites, où qu'on l'ouvre. Après un
changement, envoyez le nouveau fichier : un rendez-vous déplacé garde son
identité, et l'agenda qui en tient compte déplace l'ancien au lieu d'en
ajouter un second. Un rendez-vous annulé est à retirer à la main ; et le
programme dit quels fichiers du dossier viennent d'un autre planning, quand
quelqu'un n'a plus de rendez-vous. Un agenda demande des dates : `from` et
`to`, ou `-date`.

## Le fichier problème

Un [exemple commenté](example/problem.yaml), et
[le même en JSON](example/problem.json) :

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json
from: 2026-11-09
to: 2026-11-13
closed: [2026-11-11]
day: 08:00-17:00
breaks: 12:00-13:30
joint-groups:
  - [recruteur 2, recruteur 3]
recruiters:
  recruteur 1:
    duration: 30m
    availability: 09:00-12:00
  recruteur 2:                 # les valeurs par défaut
  recruteur 3:
candidates:
  candidat A:
    meet: [recruteur 1, recruteur 2, recruteur 3]
    priority: 2
  candidat B:
    meet: {recruteur 1: 1, recruteur 2: X, recruteur 3: 2}
    availability:
      2026-11-09: none
      2026-11-10: 08:00-12:00
```

Les clés sont en anglais, comme le reste du programme. `recruiters` et
`candidates` sont obligatoires, le reste est facultatif :

| Clé | Défaut | Sens |
|---|---|---|
| `from`, `to` | aucune | la période à planifier, les deux jours inclus (`to` : `from` par défaut), un an au plus (366 jours) ; `-from` et `-to` les remplacent |
| `not-before` | aucune | pour replanifier en cours de période : aucun nouvel entretien avant cette date (voir plus bas) |
| `weekdays` | `[mon, tue, wed, thu, fri]` | les jours de la semaine avec des entretiens (`mon` ou `monday`…) |
| `closed` | aucune | dates sans entretien : `[2026-11-11, 2026-12-25]` |
| `day` | `08:00-12:00` | disponibilité par défaut de tout le monde, chaque jour ; plusieurs plages possibles : `08:00-12:00, 14:00-17:00` |
| `breaks` | aucune | pauses comme le déjeuner (`12:00-13:30`) : pas d'entretien pendant, et jamais deux entretiens d'un candidat d'une même journée de part et d'autre |
| `duration` | `1h` | durée d'entretien par défaut (`45m`, `1h30`, `90`) |
| `step` | automatique | grille horaire, en minutes entières ; par défaut la plus grossière sur laquelle tombent toutes les durées, heures et pauses |
| `min-gap` | `0` | le temps minimal entre deux entretiens d'un candidat : une durée (`30m`, `2h`) ou des jours calendaires (`3d`) |
| `max-gap` | `0` | le temps maximal entre deux entretiens d'un candidat : une durée, des jours calendaires (`1d` : le lendemain au plus tard) ou `unlimited` ; `0` et `0` : enchaînés |
| `joint-groups` | aucun | groupes de recruteurs qui peuvent recevoir ensemble (voir plus bas) |
| `one-of` | aucun | choix faits une fois pour tout le planning : chacun est une liste de recruteurs, ou de groupes de recruteurs, dont le planning ne rencontre qu'un au plus, comme `- [Premier train, Train suivant]` (voir [Sorties et voyages](#sorties-et-voyages)) |
| `panels` | aucun | groupes de recruteurs qui reçoivent toujours ensemble, comme un jury, ou jurys nommés avec le moment où ils siègent et leur salle (voir plus bas) |
| `teams` | aucune | des recruteurs rencontrés comme un seul, en nommant l'équipe dans `meet`, avec ceux d'entre eux qui peuvent venir (voir plus bas) |
| `teams.<nom>.members` | obligatoire | les membres de l'équipe |
| `teams.<nom>.required` | tous les membres | ceux dont l'équipe ne peut pas se passer ; `[]` : n'importe lequel suffit |
| `organisations` | aucune | des groupes de candidats, les délégués d'une organisation, qui se partagent ses rencontres : n'importe lequel tient chacune (voir plus bas) |
| `organisations.<nom>.members` | obligatoire | les délégués, parmi les candidats |
| `organisations.<nom>.meet` | obligatoire | les rencontres de l'organisation, écrites comme le `meet` d'un candidat |
| `organisations.<nom>.priority` | 1 | la priorité de l'organisation dans son ensemble |
| `max-joint-size` | `0` | nombre maximal de rencontres tenues ensemble dans un entretien commun, c'est-à-dire de recruteurs quand chacun vient seul ; un jury compte pour une (`0` : sans limite) |
| `rooms` | `0` | nombre maximal d'entretiens en même temps, quels qu'en soient les participants : les salles, les tables ou les stands dont on dispose (`0` : sans limite) ; ou les salles par leur nom, avec le nombre de personnes qu'elles tiennent et leurs horaires (voir plus bas) |
| `rooms.<nom>.seats` | sans limite | le nombre de personnes que tient la salle, recruteurs compris ; `Monet: 3` abrège `Monet: {seats: 3}` |
| `rooms.<nom>.availability` | chaque jour, toute la journée | quand la salle peut servir, chaque jour ou par date |
| `useful-break` | `1h` | la plus courte attente qu'un recruteur peut employer à autre chose, pour l'objectif `recruiter-crumbs` |
| `break-spread` | aucun | écart maximal entre les nombres de pauses des recruteurs, parmi ceux qui ont au moins deux entretiens (`2` : personne n'attend plus de deux fois plus souvent qu'un autre) ; aucun : sans limite |
| `precedences` | aucune | candidats à tenir dans l'ordre : des paires de noms, `[[a, b], [a, c]]` demandant que `a` soit fini avant que `b` et `c` commencent (voir plus bas) |
| `apart` | aucun | candidats qui ne sont jamais à la même séance chez un recruteur qui a une `capacity` : des groupes de noms, `[[a, b], [c, d, e]]` |
| `objectives` | voir plus bas | objectifs, le plus important d'abord |
| `recruiters.<nom>.duration` | `duration` | durée des entretiens avec ce recruteur ; un entretien commun dure autant que sa plus longue partie |
| `recruiters.<nom>.availability` | `day` | plages du recruteur (`none` : absent), chaque jour ou par date (voir plus bas) |
| `recruiters.<nom>.min-gap` | `recruiter-min-gap` | le temps minimal entre deux entretiens de ce recruteur, de la fin de l'un au début du suivant, nuits comprises : pour mettre ses notes au propre (`30m`), pour se reposer (`12h`) ; les trajets s'y ajoutent (voir `travel`) ; `0` : aucun |
| `recruiters.<nom>.starts-at` | aucun | où il est au début de ses journées, un lieu pour chaque jour ou par date (`{2027-12-14: Hôtel}`) : un entretien dans un lieu ne commence pas avant le trajet depuis là, compté du début de sa journée (voir [Sorties et voyages](#sorties-et-voyages)) |
| `recruiters.<nom>.ends-at` | aucun | où il est à la fin de ses journées, écrit de la même façon : un entretien dans un lieu est fini le temps du trajet jusque-là avant la fin de sa journée |
| `recruiters.<nom>.continuous` | `false` | pour un invité : une fois parti des visites d'un jour, il ne revient pas ce jour-là (voir les invités, plus bas) |
| `recruiters.<nom>.capacity` | `1` | combien de candidats il reçoit à la fois, en une même séance, comme un exercice collectif (voir [Recrutement](#recrutement)) |
| `recruiters.<nom>.min-capacity` | `1` | avec une `capacity` : le plus petit nombre de places prises pour qu'une séance ait lieu ; avec moins, elle n'a pas lieu |
| `recruiters.<nom>.max-meetings` | aucune | le plus de rencontres tenues avec lui sur la période, une par candidat qui le demande, sans compter celles où un jury l'amène : les entretiens qu'une entreprise veut tenir à un forum |
| `recruiters.<nom>.max-per-day` | aucune | le plus d'entretiens qu'il tient dans une journée, une séance comptant pour un ; entre les jours, l'objectif `busiest-day` les équilibre |
| `recruiters.<nom>.min-meetings` | aucune | le moins de rencontres tenues avec lui que demande `recruiter-shortfall`, comptées de la même façon |
| `recruiters.<nom>.desks` | `1` | combien d'entretiens il tient à la fois, chacun à un bureau, avec un candidat à lui : une entreprise venue à plusieurs représentants (voir [Recrutement](#recrutement)) |
| `recruiters.<nom>.prefers` | aucune | quand il préfère recevoir, écrit comme une `availability` : un souhait et non une règle, pour l'objectif `preferred-hours` |
| `recruiters.<nom>.stand-ins` | aucun | qui peut tenir ses rendez-vous un jour où il ne vient pas, les premiers d'abord : `[Bob, Cid]` (voir `-away`). Le planning se fait sans eux, sauf pour l'objectif `uncovered` : pour un autre choix qu'il peut faire, voir `choose` |
| `recruiter-min-gap` | `0` | le `min-gap` de chaque recruteur qui n'a pas le sien, comme `10m` de battement pour tout le monde |
| `candidates.<nom>.meet` | obligatoire sans `meetings` | les recruteurs à rencontrer, un entretien chacun, dans n'importe quel ordre, ou avec leurs rangs, les durées des rencontres et les moments où elles peuvent se tenir (voir plus bas) |
| `candidates.<nom>.choose` | aucune | des entretiens à choisir parmi des recruteurs, ceux qui arrangent le planning, avec les notes que le candidat leur donne : `{count: 3, among: {Acme: 1, Bolt: 3, Coil: 2}}` (voir [Recrutement](#recrutement)) |
| `candidates.<nom>.meetings` | aucune | des rencontres avec plusieurs recruteurs à la fois, chacune telle quelle ; un recruteur peut revenir dans plusieurs (voir plus bas) |
| `candidates.<nom>.availability` | `day` | plages du candidat, chaque jour ou par date |
| `candidates.<nom>.prefers` | aucune | quand il préfère venir, écrit comme une `availability` : un souhait et non une règle, pour l'objectif `preferred-hours` |
| `candidates.<nom>.max-per-day` | aucune | le plus d'entretiens qu'il a dans une journée : `1` pour un jour chacun, avec un `max-gap` qui laisse passer les jours (`unlimited`) |
| `candidates.<nom>.priority` | `1` | plus c'est haut, plus c'est important (objectif `priorities`) |
| `candidates.<nom>.required` | `false` | `true` : une contrainte et non plus un objectif — un planning sans ce candidat est refusé et il est nommé (voir plus bas) |
| `candidates.<nom>.duration` | celle des recruteurs | durée des entretiens de ce candidat, à la place de celles des recruteurs (la durée d'une rencontre dans `meet` l'emporte) |
| `candidates.<nom>.together` | `false` | `true` : une réunion, tous les recruteurs à la fois en un seul entretien, ou rien (voir [Par usage](#par-usage)) |
| `candidates.<nom>.place` | aucun | où l'on rencontre le candidat, comme la ville d'un tournage ; aucun : pas de trajet vers lui ni depuis lui, comme un appel (voir plus bas) |
| `candidates.<nom>.track` | aucun | ce pour quoi il vient, comme le poste : chez un recruteur qui a une `capacity`, seuls les candidats du même track partagent une séance |
| `candidates.<nom>.seats` | `1` | les places qu'il prend chez un recruteur qui a une `capacity` : `2` pour un couple invité d'un bloc |
| `travel` | aucun | les trajets entre les lieux : `default`, et `journeys`, comme `[Paris, Lyon, 2h]` (voir plus bas) |

Une clé inconnue (une faute de frappe), un recruteur inconnu ou un nom donné
deux fois est une erreur, avec son numéro de ligne. Entre accolades,
`{availability: "09:00-12:00, 14:00-16:00"}`, mettez les plages entre
guillemets : YAML prend la virgule pour la fin de la valeur.

Une disponibilité est soit la même chaque jour, soit donnée **par date** :

```yaml
candidates:
  candidat A:
    meet: [recruteur 1]
    availability: 09:00-12:00              # chaque jour
  candidat B:
    meet: [recruteur 1]
    availability:                          # par date
      2026-11-03: 08:00-10:00, 14:00-17:00
      2026-11-05: 09:00-12:00
```

Une personne sans disponibilité est disponible dès que `day` le permet.
Quand la plupart des autres en ont une, c'est peut-être un oubli : la commande
les liste dans une note, sauf celles dont chaque rencontre donne ses propres
heures (voir « Les heures d'une rencontre »). Une personne dont la disponibilité est donnée par date est
absente les autres jours. Il faut alors une période, `from` et `to` dans le fichier ou
`-from` et `-to` : sans, la commande refuse de tourner, et liste les dates
trouvées dans le fichier. Sans aucune date, un fichier sans période planifie
une journée sans date, comme dans le tutoriel.

**La période.** Les entretiens ont lieu les jours de `weekdays` entre `from`
et `to`, sans les dates de `closed`. Un candidat rencontre tous ses
recruteurs dans la période, ou aucun, et un entretien ne déborde jamais
après minuit.

**Les écarts.** `min-gap` et `max-gap` encadrent le temps entre la fin d'un
entretien d'un candidat et le début du suivant. Les durées comptent le
temps ; les jours comptent les jours calendaires, de la date d'un entretien à
celle du suivant, quelles que soient les heures : avec `min-gap: 3d`, un
entretien un lundi est suivi le jeudi au plus tôt, et avec `max-gap: 1d` le
mardi au plus tard (un vendredi n'est suivi le lundi qu'avec 3 jours).

```yaml
min-gap: 0          # par défaut : enchaînés, le même jour
max-gap: 0

min-gap: 3d         # au moins trois jours entre deux entretiens
max-gap: unlimited

min-gap: 30m        # le même jour, avec 30 minutes à 2 heures entre deux
max-gap: 2h
```

**Les pauses.** Une pause de quelques minutes après chaque entretien est un
`min-gap` pour les candidats et un `recruiter-min-gap`, ou un `min-gap` qui
leur est propre, pour les recruteurs :

```yaml
duration: 10m
min-gap: 2m             # les candidats reprennent leur souffle
recruiter-min-gap: 2m   # les recruteurs écrivent leurs notes
max-gap: unlimited
```

La grille du temps tient compte des pauses : avec des entretiens de dix
minutes et une pause de deux, l'entretien suivant commence douze minutes
après le premier, pas vingt. Quand la pause des candidats rend la grille
cinq fois plus fine, la recherche passe d'abord la moitié de son temps sur
la grille plus grossière, la pause arrondie au-dessus, puis repart de là
avec la pause exacte, pour que la grille plus fine ne la ralentisse pas. Un `step` écrit dans le fichier est gardé tel
quel ; quand le `min-gap` ou le `max-gap` des candidats n'en est pas un
multiple, `-check` dit ce que cela coûte (avec `step: 10m` et `min-gap: 2m`,
deux entretiens d'un candidat sont à vingt minutes d'écart au moins), et un
`recruiter-min-gap` qui n'en est pas un multiple est refusé. Un `max-gap` ne
fixe pas la grille : il est arrondi en dessous, et `-check` prévient quand
il n'en reste rien.

**Les salles.** `rooms` limite le nombre d'entretiens tenus en même temps,
quels qu'en soient les participants : les salles, les tables ou les stands
dont on dispose. Rien d'autre ne le borne, et vingt recruteurs libres à dix
heures sont tous rencontrés à dix heures si le fichier ne dit pas le
contraire — ce qui est juste quand chacun reçoit dans son bureau, et faux
dans un hall qui a quatre tables. `0`, la valeur par défaut, ne limite rien.

Des salles qui ne se valent pas ont un nom, et un nombre de personnes,
**recruteurs compris** : un candidat devant deux personnes a besoin de trois
places. Une salle peut avoir ses propres horaires, chaque jour ou par date,
écrits comme partout ailleurs. Le programme dit alors la salle de chaque
entretien : à l'écran, sur la page à imprimer, dans le tableau (colonne
`room`) et dans le planning (`room: Hopper`).

```yaml
rooms:
  Hopper: {seats: 5, availability: 09:00-12:00}   # prise par d'autres l'après-midi
  Monet: 3                                        # trois personnes, toute la journée
  Cour:                                           # tout le monde, toute la journée
```

Aucun entretien n'est tenu sans une salle où tout le monde tient, jusqu'à la
fin. Les salles sont données en dernier, de façon que les recruteurs en
changent le moins possible, autant que le programme le trouve ; elles ne pèsent pas sur
les objectifs. Une séance à plusieurs (voir `capacity`) prend une salle pour
tous ceux qu'elle peut recevoir, même s'ils viennent moins nombreux. Un
rendez-vous annoncé (`fixed: true`) garde la salle écrite dans le planning,
et les autres gardent la leur quand c'est possible. Si cette salle n'est plus
dans le fichier, le rendez-vous reste et une autre salle est donnée, ce qu'une
note signale. Une salle n'a rien à voir
avec `place`, qui sert aux trajets. Exemple complet : [une journée
d'entretiens dans trois salles](example/fr/rooms.yaml).

**La même attente pour tous.** `break-spread` borne l'écart entre le
recruteur qui attend le plus souvent et celui qui attend le moins : avec
`break-spread: 2`, personne n'attend plus de deux fois plus souvent qu'un
autre. C'est une contrainte dure et non un objectif, donc elle ne se
négocie jamais contre un meilleur score ailleurs : un planning qui l'enfreint
est refusé, par la recherche comme par `-check`. Elle compare les recruteurs
qui ont au moins deux entretiens, puisqu'un seul entretien n'est pas de
l'attente et qu'il n'y a là rien à partager équitablement — les compter
tirerait le minimum à zéro et la règle ne dirait plus que ceci : personne
n'attend plus de deux fois. Omettre la clé ne limite rien ;
`break-spread: 0` est une limite de zéro, qui demande que chaque recruteur
attende exactement aussi souvent que les autres. Les deux ne sont pas la
même chose.

```yaml
rooms: 14                                # un hall de quatorze tables
break-spread: 2                          # l'attente répartie également
objectives: [meetings, recruiter-breaks]
```

**L'ordre entre candidats.** Les rangs de `meet` ordonnent les entretiens
d'**un** candidat ; `precedences` ordonne les candidats entre eux. Chaque
entrée est une paire, le premier fini avant que le second commence : chaque
entretien du premier se termine au plus tard quand commence chaque
entretien du second.

```yaml
precedences:
  - [présélection, jury]     # le jury ne voit personne avant la présélection
  - [présélection, débrief]
  - [jury, débrief]          # et le débrief vient en dernier
```

Des paires plutôt que des rangs, parce qu'une paire ne dit que ce qu'elle
dit. Les rangs découpent les candidats en couches, et deux candidats de
couches différentes sont alors ordonnés même là où rien ne le demande ; une
couche écrite sous la forme des paires qu'elle représente demande exactement
ce qu'elle veut dire. La clé est optionnelle et ne pèse que les ordres
réellement nécessaires.

Un candidat non planifié ne retient personne : l'ordre s'applique entre les
entretiens qui ont lieu. Un cycle est refusé, en nommant le tour, puisqu'un
cycle réparti sur plusieurs lignes n'a pas de paire fautive à montrer.

**L'ordre.** `meet` est une liste, dans n'importe quel ordre, ou les
recruteurs avec leurs rangs : le rang 1 d'abord, puis le rang 2, et ainsi de
suite ; `X` (ou `any`, ou rien) à n'importe quel moment. Avec
`{recruteur 1: 1, recruteur 2: X, recruteur 3: 2}`, le recruteur 1 passe
avant le recruteur 3, et le recruteur 2 avant, entre ou après. Plusieurs
recruteurs peuvent avoir le même rang, dans n'importe quel ordre entre eux ;
un entretien commun ne mélange jamais deux rangs.

**La durée d'une rencontre.** Une rencontre peut avoir sa propre durée, à la
place du `duration` du candidat, ou sinon de celui du recruteur : `meet:
{Alice: 15m, Bob: 6m}`, ou avec un rang, `{Alice: {rank: 1, duration: 15m}}`.
Un nombre seul est un rang : une durée s'écrit avec son unité (`15m`,
`1h30`). Un entretien commun dure autant que sa plus longue rencontre.

**Les heures d'une rencontre.** Une rencontre peut avoir ses propres
disponibilités, les seuls moments où elle peut se tenir, dans la limite de
celles du candidat et du recruteur : `meet: {Guide: {availability:
09:00-12:00}}`, chaque jour ou par date, écrites comme celles d'une
personne. Une visite qu'un guide ne fait que le matin, un train pris à son
heure : les heures s'écrivent une seule fois, sur la rencontre qu'elles
concernent. Avec un choix, chaque alternative a les siennes ([un train ou
l'autre](example/fr/trains.yaml)). La clé s'écrit dans une entrée de `meet`
entre accolades, celle d'un candidat ou d'une organisation : un jury
rencontré par son nom siège à ses propres heures, données dans `panels`, et
une équipe a celles de ses membres. Une rencontre dont les heures sont
données par date compte pour `urgency` comme une personne dont la
disponibilité l'est : le candidat qui ne rencontre quelqu'un qu'à une date
ne peut venir qu'à cette date (voir `urgency`, plus bas). `-check` signale
une rencontre qui ne tient pas dans ses propres heures, dans les heures de
la journée et hors des pauses. Il ne compte pas les personnes, ni des
heures qui tombent toutes sur des jours fermés ; et quand une visite réunit
plusieurs choix, une alternative est comparée aux rencontres toujours
tenues, pas aux alternatives des autres choix. Son silence ne prouve pas
qu'une rencontre peut se tenir.

**Groupes communs.** Un candidat qui doit rencontrer des recruteurs d'un même
groupe **peut** les voir en un seul entretien commun, ou séparément. Un
recruteur peut appartenir à plusieurs groupes, et un entretien commun
demande que tous ses recruteurs soient dans un même groupe : avec
`[[R2, R3], [R3, R4]]`, 2+3 et 3+4 sont possibles, 2+4 non. Un recruteur sans
groupe reçoit toujours seul ; sans groupes, tous les entretiens sont
individuels.

**Jurys.** Des recruteurs qui reçoivent toujours ensemble, comme un jury :
`panels: [[Alice, Bob, Chloé]]`. Les membres d'un jury qu'un candidat doit
rencontrer, il les rencontre en un seul entretien, sans personne d'autre, ou
pas du tout : jamais l'un après l'autre. Un recruteur appartient à un jury au
plus, et alors à aucun groupe commun ; `max-joint-size` ne s'applique pas aux
jurys. Exemple complet : [une commission de
recrutement](example/fr/panel.yaml).

**Jurys nommés.** Un jury peut aussi avoir un nom, les moments où il siège et
sa salle ; le candidat le rencontre alors par son nom, et peut en rencontrer
un parmi plusieurs, comme un choix : une soutenance devant l'un des jurys de
la semaine.

```yaml
panels:
  Jury 1: {members: [Ana, Bea, Cal], availability: {2026-06-15: 09:00-12:00}, place: Salle A}
  Jury 2: {members: [Ana, Dan, Eve], availability: {2026-06-16: 14:00-17:00}, place: Salle B}
candidates:
  Étudiant:
    meet: {Directeur: {}, Jury 1: {choice: jury}, Jury 2: {choice: jury}}
    together: true
```

Les moments d'un jury sont ceux où il siège, en plus des disponibilités de
ses membres, qui peuvent siéger dans d'autres jurys à d'autres moments (Ana
ici). Quelqu'un que le candidat rencontre pour son propre compte et qui siège
dans le jury choisi, un directeur dans le jury, n'est là qu'une fois. Un jury
qui a une salle et qu'on rencontre seul demande de donner plutôt cette salle
au candidat. Exemple complet : [des soutenances devant l'un de trois
jurys](example/fr/defences.yaml).

**Équipes.** Une équipe, ce sont des recruteurs rencontrés comme un seul,
avec ceux d'entre eux qui peuvent venir : le candidat nomme l'équipe dans
`meet`, et rencontre en un seul entretien les membres dont l'équipe ne peut
pas se passer (`required`, tous quand la clé est omise) et les autres qui
sont libres à ce moment-là : une équipe de recrutement où la responsable
doit être là et où les autres viennent avec leurs propres questions. Avec
`required: []`, un seul membre, n'importe lequel, suffit.

```yaml
teams:
  Recrutement: {members: [Mia, Noah, Olga], required: [Mia]}
recruiters:
  Mia: {capacity: 3}
  Noah: {capacity: 2}
  Olga: {capacity: 3}
candidates:
  Anselme: {meet: [Recrutement, Farah]}
```

Une équipe compte pour une seule rencontre dans `meetings`, quels que
soient ceux qui viennent, et `team-members` compte les membres présents.
Il vient en dernier par défaut quand un candidat rencontre une équipe : un
membre qui n'est pas obligatoire ne vient alors que là où rien de ce qui
passe avant n'y perd, comme un recruteur qui sinon ne viendrait pas ce
jour-là. Placez-le plus tôt pour les faire venir à ce prix. Une équipe dont
les membres ont une `capacity` reçoit plusieurs candidats à la fois, autant
que tous ses membres présents peuvent en recevoir : avec Noah, qui a de la
place pour deux, une séance en tient deux au plus ; Mia et Olga seules en
tiennent trois. Seuls les mêmes membres de la même équipe partagent une
séance, et un membre garde ses autres rendez-vous et peut être dans
plusieurs équipes. Une équipe ne prend ni choix ni salle à elle.

La rencontre avec une équipe peut elle-même être facultative,
`meet: {Farah: {}, Recrutement: {optional: true}}` : le candidat est servi
sans elle, et elle a lieu, ou pas du tout, avec les membres dont l'équipe ne
peut pas se passer et ceux des autres qui sont libres — l'équipe au complet
pour un candidat qui n'aurait qu'à gagner à la rencontrer, quand sa journée
le permet. Tenue, elle compte une rencontre dans `meetings` et dans la part
de `fair-share`, et ses membres dans `team-members` : l'un des trois doit
figurer dans les `objectives` pour qu'elle ait lieu, ce que signale `-check`. Exemple complet : [une équipe de
recrutement, deux candidats à la fois](example/fr/team.yaml).

**Organisations.** Une organisation envoie plusieurs délégués, et n'importe
lequel d'entre eux peut tenir chacune de ses rencontres : une entreprise sur
un salon, dont les gens se répartissent les stands à visiter. Son `meet`
s'écrit comme celui d'un candidat (recruteurs, choix, équipes, invités,
rangs, durées), et chacune de ses rencontres est tenue une fois, par le
délégué que choisit la recherche. Un délégué garde ses propres rencontres,
et peut n'en avoir aucune : écrit seul, `Alice:`, ou avec `meet: []` à côté
d'autres clés.

```yaml
organisations:
  Acme: {members: [Alice, Bruno], meet: [Rose, [Sam, Tom]], priority: 2}
recruiters: {Rose: , Sam: , Tom: , Victor: }
candidates:
  Alice:
  Bruno: {meet: [Victor]}
```

L'organisation compte comme un candidat dans `complete-candidates`,
`priorities` et `urgency` : complète quand chacune de ses rencontres est
tenue, par qui que ce soit ; ses jours restants sont ceux où l'un ou l'autre
délégué peut venir avec ses recruteurs. Ses rencontres comptent une fois
dans `meetings`, et la sortie range celles qui restent sous son nom. Deux
délégués ne tiennent jamais ensemble la même rencontre. `fair-share` ne
répartit pas les rencontres d'une organisation, et les refuse.

Quand les candidats choisissent entre plusieurs jurys et que chacun amène
ses propres personnes (un directeur, un rapporteur), mettez
`recruiter-places` parmi les objectifs : la recherche regroupe alors
devant le même jury les candidats d'une même personne avant de fixer la
moindre heure, et cette personne va dans moins de salles. Avant ou après
`recruiter-visits` et `recruiter-breaks`, cela revient au même ; tout à la
fin, il ne lui reste plus grand-chose à décider. Placez `recruiter-idle`
après les visites ou les pauses : ce sont des comptes, que beaucoup de
plannings partagent, et le temps d'attente les départage et mène la
recherche vers moins de visites et de pauses. Par exemple :
`[complete-candidates, recruiter-places, recruiter-visits, recruiter-idle]`.

**Rencontres.** `meet` donne un entretien par recruteur ; `meetings` donne
des rencontres avec plusieurs recruteurs à la fois, telles quelles, sans
personne d'autre, où un recruteur peut revenir : le tournage d'un épisode,
avec l'animatrice et le cadreur, puis avec eux et un invité ; ou un
candidat qui voit le responsable seul, puis avec un collègue.

```yaml
candidates:
  épisode Lille:
    meetings:
      - {with: [Animatrice, Cadreur], duration: 1h, times: 2}   # deux rencontres pareilles
      - {with: [Animatrice, Cadreur, Nathan], duration: 2h, rank: 2, name: entretien}
```

`times` répète une rencontre (64 fois au plus, le plus d'entretiens
qu'un candidat tient), `rank` ordonne les rencontres comme dans
`meet` (`1` d'abord, `X` n'importe quand). Une rencontre dure sa
`duration`, sinon celle du candidat, sinon la `duration` par défaut du
fichier, jamais celle d'un recruteur, puisqu'ils sont plusieurs. Le
candidat a tout `meet` et tout `meetings`, ou rien ; les écarts (`min-gap`,
`max-gap`) valent entre tous ses entretiens, et le `min-gap` d'un recruteur
entre deux rencontres d'un même candidat aussi. `together: true` est un
raccourci pour une seule rencontre avec tout `meet` : il ne va donc pas avec
`meetings`. `name` distingue une rencontre dans un fichier de planning, et
nulle part ailleurs : le planning dit quel entretien la tient, quoi que
d'autre lui ressemble (voir *Suivre, arrêter et reprendre*) ; un candidat a une
seule rencontre d'un nom, ses copies (`times`) mises à part.

**Lieux et trajets.** Un candidat peut avoir un lieu, `place`, comme la
ville d'un tournage ; les recruteurs vont de l'un à l'autre. Entre deux
entretiens d'un recruteur à des lieux différents, il lui faut le trajet,
plus son `min-gap`, nuits comprises. Les trajets sont des estimations hautes
que vous donnez, de porte à porte : le programme ne calcule aucun
itinéraire.

```yaml
travel:
  default: 5h                 # tout trajet non listé
  journeys:
    - [Paris, Lyon, 2h30]     # dans les deux sens
    - [Lyon, Marseille, 2h]
candidates:
  épisode 1:
    meet: [Animatrice, Invité 1]
    together: true
    place: Lyon
```

Un trajet par d'autres lieux compte quand il est plus court : Paris à
Marseille prend au plus 2h30 plus 2h ici. C'est ce qui rend un défaut
dangereux, puisqu'il relie tous les couples : avec `default: 10m`, deux
lieux ne sont jamais à plus de vingt minutes l'un de l'autre, quoi que dise
le fichier, et un trajet long écrit pour interdire une liaison ne
l'interdit pas. **Un défaut n'est sûr que si tous les trajets listés sont
plus courts que lui** — comme les `5h` ci-dessus. À côté d'une liste
complète il n'est jamais consulté, et `-check` le dit : retirez-le, pour
qu'un lieu ajouté plus tard sans ses trajets soit refusé plutôt que doté
d'une valeur que rien ne vérifie. Sans `default`, les trajets n'ont pas à
lister chaque paire : une paire atteinte par d'autres lieux coûte ce
passage, donc Paris à Marseille n'a pas besoin de ligne une fois Paris à
Lyon et Lyon à Marseille donnés. `-check` affiche les temps ainsi déduits,
avec le chemin emprunté, pour qu'on puisse les relire avant de s'y fier.
Deux lieux que rien ne relie sont refusés : il n'y a aucun temps avec quoi
planifier, et les tenir pour un même lieu est la façon dont un planning
devient infaisable le jour venu. Avec un `default`, la commande signale un
lieu qu'aucun trajet ne nomme, peut-être une faute de frappe. Un candidat sans
lieu ne demande aucun trajet, mais un recruteur doit quand même aller de
Paris à Lyon autour de lui. Sur la grille du temps, les trajets sont
arrondis aux 5 minutes supérieures : `2h07` compte pour `2h10`, plutôt que
de faire une grille d'une minute. Exemple complet : [une
tournée](example/fr/tour.yaml).

**Les trajets tiennent ensemble.** Un trajet par d'autres lieux compte
quand il est plus court, donc les temps que vous donnez doivent être
cohérents : Paris-Dijon ne peut pas durer plus que Paris-Lyon puis
Lyon-Dijon. Deux conséquences, surprenantes toutes les deux. Un **trajet
par défaut relie tous les couples de lieux** : avec un défaut de dix
minutes, deux lieux ne sont jamais à plus de vingt minutes l'un de
l'autre, quoi que dise le fichier — un trajet long donné pour interdire
une liaison ne l'interdit pas. Et **un défaut de zéro n'est pas « pas de
liaison », c'est une liaison gratuite** : tout couple absent du fichier
devient un passage sans coût. Un lieu cité dans `journeys` est un lieu
même si aucun candidat n'y est rencontré, donc un nom mal orthographié
ouvre un passage que personne ne voulait. Le programme signale chaque
trajet qu'un passage rend plus court que ce que vous avez indiqué.

**La période suivante.** `-rest` réécrit le fichier problème, sans les
candidats servis ; les autres gardent toutes leurs rencontres. La période
(`from`, `to`, `not-before`), planifiée, est retirée, pour choisir la
suivante. Tout le reste est conservé tel quel, les commentaires aussi en
YAML (mais pas les lignes vides), pour que le fichier de la période suivante
se modifie à la main comme le premier : nouveaux candidats, nouvelles
disponibilités…

### Dans un éditeur

Les schémas JSON du [fichier problème](schema/problem.schema.json) et du
[fichier plan](schema/plan.schema.json) permettent à un éditeur de vérifier
les fichiers pendant la saisie, avec la complétion et la documentation de
chaque clé. Dans VS Code, pour le YAML (avec l'extension YAML de Red Hat),
une première ligne comme :

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json
```

et pour le JSON, une clé :

```json
{"$schema": "https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json"}
```

Un chemin relatif vers une copie locale du schéma marche aussi. La clé
`$schema` est ignorée par la commande.

### Avec un assistant IA

Pour ne pas écrire le YAML soi-même : [une consigne](prompt/fr.md) à copier
dans un assistant IA (Claude, ChatGPT, Mistral…), suivie de vos règles en
français courant (« chaque candidat voit d'abord la RH 30 minutes, puis le
manager… »). L'assistant écrit le fichier, commenté règle par règle, et dit
ce qu'il a supposé ; le programme le vérifie, et une erreur, avec son numéro
de ligne, se recolle dans l'assistant pour qu'il corrige.

Ce que vous tapez part chez le fournisseur de l'assistant : donnez des noms
de remplacement (`Candidat 1`, des initiales), et remettez les vrais noms
dans le fichier ensuite. La démo et le programme, eux, n'envoient rien.

### À partir d'un tableau

Les noms et les disponibilités sont souvent déjà dans un tableau : un
tableur, les réponses à un formulaire, un sondage de dates. Enregistrez-le en
CSV, puis :

```sh
igiveyouarendezvous -import reponses.csv -into probleme.yaml reglages.yaml
```

`reglages.yaml` est un fichier problème qui peut n'avoir que les réglages,
`day`, `breaks`, `duration`, et les recruteurs ; ne le donnez pas pour partir
du tableau seul. Les personnes du tableau y sont ajoutées, et le résultat est
un fichier problème comme un autre, `probleme.yaml`, à relire avant de
planifier. Le programme dit ce qu'il a compris : qui est nouveau, les jours,
quelles colonnes il n'a pas lues. Quelqu'un qui est déjà dans le fichier,
quels que soient les majuscules et les accents, prend ce que dit le tableau et
garde le reste, ses heures des autres dates comprises.

Deux formes sont lues :

- **une ligne de titres, puis une ligne par personne** (ou par rencontre :
  les lignes d'une même personne s'additionnent). Les colonnes, dans
  n'importe quel ordre, en français ou en anglais : `nom`, ou `prénom` et
  `nom` (`candidat` et `recruteur` disent ce qu'ils sont et, côte à côte, qui
  rencontre qui) ; `rencontre`, qui ils rencontrent, séparés par des virgules ; `disponibilités` ; `priorité`,
  `durée`, `lieu`, `poste`, `places`. Une colonne qui a pour titre une date,
  seule ou avec une heure (`2 novembre 2026`, `02/11/2026 9h-10h`, ou une
  ligne d'une grille de Google Forms, `Vos disponibilités [lundi 2
  novembre]`), dit quand ils sont libres : `9h-12h, 14h-16h`, `à partir de 14h`, `matin`,
  `toute la journée`, `oui`, ou rien pour pas du tout ;
- **le sondage de dates de Framadate**, tel qu'il l'exporte : chaque créneau
  où l'on a répondu oui, et ceux où l'on a répondu « si nécessaire », que le
  programme compte et signale.

Qui a répondu deux fois à un sondage ou à un formulaire a changé d'avis : la
dernière réponse compte. Sans colonne qui dise qui ils rencontrent, les
nouveaux candidats rencontrent tous les recruteurs. Les dates donnent la
période quand le fichier n'en a pas. Ce qui se lit de deux façons est refusé
plutôt que deviné : `2-4`, qui peut être le matin ou l'après-midi ; une date à
côté du mauvais jour de la semaine ; 02/11/2026, si rien d'autre dans le
tableau ne tranche, ni `-import-dates` (dans un tableau en français, le jour
vient d'abord). Deux
petits tableaux pour essayer : [un sondage](example/tables/framadate.csv),
[un formulaire](example/tables/form.csv). La démo lit aussi un tableau, qui
reste dans votre navigateur.

## Par usage

Le programme place des « candidats » qui doivent rencontrer des
« recruteurs », chacun à un seul endroit à la fois. Bien d'autres plannings
entrent dans ce moule : les noms des clés restent, seul leur sens change.

La plupart des clés ci-dessous ne servent qu'à un usage ; absentes, elles ne
changent rien pour les autres. Un réglage sans rien après ses deux-points, ou
avec `~`, est un réglage absent, qu'il soit du fichier, d'un recruteur ou d'un
candidat (un éditeur qui lit le schéma du fichier le signale). Ce n'est vrai
ni d'un nom (`Ada:` est un recruteur avec les réglages du fichier), ni de
`recruiters:` et `candidates:` eux-mêmes (vides, et non manquants), ni d'une
date, ni, rang mis à part, à l'intérieur d'une entrée de `meet`, `meetings` ou
`choose`, où une valeur est attendue.

### Recrutement

Les entretiens proprement dits : candidats, recruteurs, rangs, entretiens
communs et jurys (voir [le fichier problème](#le-fichier-problème)),
priorités et urgence. Voir
[example/fr/problem.yaml](example/fr/problem.yaml),
[example/fr/panel.yaml](example/fr/panel.yaml) et
[example/fr/assessors.yaml](example/fr/assessors.yaml).

**Un recruteur parmi plusieurs** s'écrit avec une liste dans la liste de
`meet` : `meet: [Manager, [Ada, Ben, Cléo]]` fait voir le manager et un des
trois évaluateurs, celui qui arrange le planning. Dans la forme en mapping,
les alternatives portent le même `choice`, un nom au choix, et partagent
leur rang : `{Manager: 1, Ada: {rank: 2, choice: évaluateur}, Ben: {rank: 2,
choice: évaluateur}}`. Dans une réunion, c'est une liste dans `with` :
`{with: [Animateur, [Caméra 1, Caméra 2]]}`. Le candidat est complet avec
n'importe lequel d'entre eux, le choix compte pour une rencontre dans
`meetings`, et les autres ne sont pas à planifier plus tard : on n'en avait
pas besoin. Avec `optional: true` sur chacun, le choix est un invité qui
peut être n'importe lequel, ou personne. Un choix n'est jamais vu deux fois
dans une même rencontre, même conjointe, et ses alternatives ne sont pas
membres d'un panel, qui se voit entier. Voir
[example/fr/assessors.yaml](example/fr/assessors.yaml).

**Des entretiens à choisir, avec des préférences** — un forum ou une
conférence où chaque étudiant rencontre trois entreprises sur quinze,
d'après ce qu'il a dit de chacune — s'écrivent avec `choose` :

```yaml
candidates:
  Ada:
    choose: {count: 3, among: {Acme: 1, Bolt: 3, Coil: 2, Dyna: 5}}
```

Ada a trois entretiens, chacun avec une entreprise différente des quatre,
celles qui arrangent le planning. Les nombres sont ses notes, de 1, « très
intéressée », à 99 (5 vaut « pas du tout » sur une échelle de cinq) ; sans
elles, `among` est une simple liste. `regret` compte à part chaque regret
qu'un candidat peut avoir, 256 au plus : une échelle de cinq ou de dix
suffit largement. `preferences` abaisse les notes
additionnées sur les candidats, un choix non tenu comptant sa plus mauvaise
note, et `regret` ce que chaque candidat obtient au-dessus du mieux qu'il
pouvait avoir, le moins bien servi d'abord : `[complete-candidates, regret,
preferences]` demande, comme le problème d'affectation d'entretiens de
CSPLib, le moins de candidats loin de leur mieux, puis les meilleures notes
au total. Un candidat peut avoir plusieurs groupes, dans une liste, et
`meet` en plus, sans les recruteurs de `choose`. Les notes restent dans le
problème : un planning ne les montre pas, seulement les valeurs des
objectifs, ni la sortie, sauf si `-show-scores` le demande. Voir [example/fr/jobfair.yaml](example/fr/jobfair.yaml).

Une entreprise qui veut un certain nombre d'entretiens, et pas plus, a
`max-meetings`, le plus de rencontres tenues avec elle, et `min-meetings`,
le moins de rencontres que demande l'objectif `recruiter-shortfall` : en
tête des objectifs, il fait des minimums des règles partout où ils peuvent
être tenus, comme dans `[recruiter-shortfall, complete-candidates, regret,
preferences]`.

**Plusieurs entretiens à la fois**, une entreprise venue à plusieurs
représentants, s'écrit avec `desks` sur le recruteur : `Acme: {desks: 2}`
tient jusqu'à deux entretiens en même temps, chacun à son bureau, avec son
candidat, de son début à sa fin. Chaque bureau a les disponibilités, le
`min-gap` et la durée du recruteur. Un candidat rencontre Acme une seule
fois, à un bureau, par `meet` comme par `choose`, et `min-meetings` et
`max-meetings` comptent les rencontres de tous les bureaux. Le planning dit
le bureau de chaque entretien : `Acme (desk 2)` dans la sortie, `desk: 2`
dans le planning, une colonne `desk` dans le tableau ; les bureaux d'un
recruteur sont numérotés dans l'ordre de leurs premiers entretiens. Dans un
planning repris (`-start`), un entretien sans bureau prend le premier libre
pour lui, `min-gap` et trajets compris, une fois placés ceux qui ont un
bureau ; `desk: 1` est le seul bureau d'un recruteur qui n'en a qu'un.
`changes` et `changed-agendas` comparent les recruteurs, pas leurs bureaux :
un entretien passé à un autre bureau du même recruteur, à la même heure,
n'est pas un changement. Pour les objectifs sur les journées des
recruteurs, comme `recruiter-idle` ou `busiest-day`, chaque bureau a sa journée. Un tel
recruteur reçoit seul : pas d'entretien commun, de jury ni d'équipe, pas de
séance (`capacity`), pas d'invité, pas d'accompagnant, pas dans une
rencontre à plusieurs (`meetings`), pas demandé par un candidat qui voit
tout le monde ensemble (`together`), et pas avec `recruiter-fair-share`,
qui ne le distinguerait pas de ses bureaux.

**Plusieurs candidats à la fois**, pour un exercice collectif ou une
présentation, s'écrit avec une `capacity` sur le recruteur : `Farah:
{capacity: 4}` reçoit jusqu'à quatre candidats en une même séance. Ceux
d'une séance arrivent et repartent ensemble, au même endroit, et partagent
leur `track`, ce pour quoi ils viennent, comme le poste : `Anselme: {track:
développeur, meet: [Farah, Gaspard]}`. La capacité vaut pour tous les
entretiens de ce recruteur, une séance peut ne compter qu'un candidat, et le
programme choisit le nombre de séances, leurs horaires et qui va dans
laquelle. Pour le candidat, c'est une rencontre comme une autre, qui
s'enchaîne avec ses entretiens en tête à tête chez les autres recruteurs ;
pour le recruteur et pour les salles, une séance compte une fois. À la
reprise d'un planning (`-start`), une séance déjà annoncée garde ses places
libres : les candidats planifiés ensuite peuvent encore la rejoindre. Un
tel recruteur siège seul : pas d'entretien commun, pas de jury, pas
d'invité ; mais on peut choisir entre plusieurs (voir [Dîners et
groupes](#dîners-et-groupes)). Les journées d'un problème à séances ne sont pas
re-horodatées d'un bloc : celles des recruteurs peuvent en sortir un peu
moins rangées. Voir [example/fr/sitting.yaml](example/fr/sitting.yaml).

### Dîners et groupes

Un dîner, une table de joueurs ou un atelier est un recruteur qui a une
`capacity`, et les convives sont les candidats :

```yaml
apart:
  - [Iris, Jonas]                # pas à la même table, quel que soit le soir
objectives: [complete-candidates, encounters]
recruiters:
  Dîner du lundi: {capacity: 6, min-capacity: 4, availability: {2027-03-08: 20:00-22:00}}
  Dîner du mardi: {capacity: 6, min-capacity: 4, availability: {2027-03-09: 20:00-22:00}}
candidates:
  Ada et Bert:
    seats: 2                     # un couple : deux chaises
    choose: {count: 1, among: [Dîner du lundi, Dîner du mardi]}
```

`min-capacity` est le plus petit nombre de places prises pour qu'un dîner ait
lieu : avec moins de monde il n'a pas lieu, et ceux qui y venaient sont
placés ailleurs ou laissés de côté. Un dîner déjà annoncé (`-start`, figé) a
lieu quel que soit le nombre de convives. `seats` compte les chaises de ceux
qu'on invite d'un bloc, un couple ou une famille, dans les deux nombres.
`apart` sépare des convives à table, et ne dit rien de leurs autres
rendez-vous. `choose` fait venir un convive à quelques-uns des soirs, ceux
qui arrangent le planning, `meet` à ceux qu'il nomme.

`encounters`, parmi les objectifs, compte les paires de convives qui ont été
à la même table au moins une fois, et en veut le plus possible : deux
convives qui se retrouvent trois fois comptent pour une paire, donc les
tables se mélangent. Il est prouvé le meilleur quand chacun a vu autant de
têtes nouvelles que ses places le permettent. Pour plusieurs tables à la même
heure, écrivez un recruteur par table. Voir
[example/fr/dinners.yaml](example/fr/dinners.yaml).

### Réunions, enregistrements et tournages

**Réunions : tout le monde à la fois.** Avec `together: true`, un candidat
rencontre tous ses recruteurs en un seul entretien, quels que soient les
groupes communs, ou pas du tout : un enregistrement, une partie, une réunion.
Le programme trouve un moment où tous sont libres ; s'il n'y en a pas, la
réunion n'est pas planifiée (et signalée comme impossible), jamais découpée
en morceaux. `duration` sur le candidat donne sa durée. Une réunion seule,
c'est ce que fait un sondage comme Doodle ; le programme aide quand plusieurs
réunions se disputent les mêmes personnes.

```yaml
from: 2026-11-16
to: 2026-11-20
day: 09:00-18:00
recruiters:              # les personnes
  Camille (animatrice):
  Ada: {availability: {2026-11-17: 09:00-12:00, 2026-11-19: 14:00-18:00}}
  Blaise: {availability: {2026-11-19: 09:00-18:00}}
candidates:              # les émissions
  les joies de la recherche opérationnelle:
    meet: [Camille (animatrice), Ada, Blaise]
    together: true
    duration: 2h
  une courte sur la planification:
    meet: [Camille (animatrice), Blaise]
    together: true
    duration: 30m
```

L'animatrice est de chaque émission : comme un « recruteur » ne fait qu'une
chose à la fois, deux enregistrements ne se chevauchent jamais, pas plus que
pour les invités communs à plusieurs émissions. Exemples complets : [les
enregistrements d'une émission](example/fr/show.yaml), [des parties de jeu de
rôle](example/fr/roleplay.yaml) dont la meneuse de jeu anime deux tables.

**Un tournage sur plusieurs jours d'affilée.** Le tournage est un candidat ;
chacun de ses jours est un jury nommé, avec toute l'équipe ; les rangs
donnent l'ordre des jours, et les écarts les font se suivre :

```yaml
min-gap: 1d
max-gap: 1d
panels:
  Équipe jour 1: {members: [Ada, Blaise]}
  Équipe jour 2: {members: [Ada, Blaise]}
candidates:
  le tournage:
    duration: 6h
    meet: {Équipe jour 1: 1, Équipe jour 2: 2}
```

Sans deux jours d'affilée avec toute l'équipe, le tournage n'est pas
planifié. Ada est Ada les deux jours : un autre enregistrement de la même
personne, dans le même fichier, ne peut pas tomber un jour du tournage.
(Avant la v0.20, chacun devait figurer une fois par jour, `Ada jour 1` et
`Ada jour 2`, et le programme ne voyait pas que c'était la même personne.)

**Des tournages dans plusieurs villes.** Le tournage d'un épisode est un
candidat, à son lieu, `place`, avec ses rencontres, `meetings` :
l'animatrice et le cadreur, seuls ou avec un invité, tous recruteurs.
L'équipe va d'une ville à l'autre avec les trajets de `travel`, qui peuvent
compter le temps de ranger le matériel : un `min-gap` s'appliquerait aussi
entre deux rencontres d'un même tournage. Voir [l'exemple d'une
tournée](example/fr/tour.yaml).

### Un programme : colloques et jeux

**Un programme : une chose après l'autre.** Pour un colloque dans une seule
salle, le colloque est le candidat et les intervenants ses recruteurs : il
n'est qu'à un endroit à la fois, donc les interventions s'enchaînent. La
`duration` de chaque intervenant est la durée de son intervention, les rangs
mettent l'ouverture en premier et la clôture en dernier, et leurs
disponibilités fixent leurs jours ([exemple complet](example/fr/colloquium.yaml)) :

```yaml
day: 09:00-12:00, 14:00-17:00   # le déjeuner comme un trou dans la journée : interventions avant et après
max-gap: unlimited
objectives: [complete-candidates, earliest]
candidates:
  colloque:
    meet: {ouverture: 1, Ada: 2, Blaise: 2, Grace: 2, clôture: 3}
```

Quelques pièges :
- le déjeuner se met dans `day`, pas dans `breaks` : une pause interdit les
  entretiens d'un candidat de part et d'autre dans la même journée, donc une
  journée n'aurait d'interventions que le matin ou que l'après-midi ;
- l'objectif `candidate-wait` compte le déjeuner comme de l'attente et tasse
  les interventions le matin : ne le mettez pas ;
- tout ou rien : un intervenant impossible à placer laisse tout le colloque
  non planifié (l'affichage dit qui) ; une seule salle.

Les jeux de rôle fonctionnent de même : chaque partie est un candidat, les
joueurs et le meneur ses recruteurs. Voir
[example/fr/roleplay.yaml](example/fr/roleplay.yaml) et
[example/fr/colloquium.yaml](example/fr/colloquium.yaml).

### Sorties et voyages

Pas seulement des entretiens, et pas seulement une journée de travail : le
même fichier planifie [deux jours de voyage en train](example/fr/trip.yaml),
commenté ligne à ligne. Le modèle se retourne : la famille ou le groupe est
un recruteur, qui n'est qu'à un endroit à la fois ; chaque lieu est un
recruteur aussi, dont les disponibilités sont les heures d'ouverture ;
chaque visite est un candidat, une rencontre entre les deux. L'hôtel et les
trains sont `required`, une amie se joint à certaines visites en invitée,
et le déjeuner se prend à l'un de deux endroits.

Un trajet est une durée, pas un horaire : un train qui part à une heure
s'écrit donc en trois candidats, chacun épinglé par une fenêtre de sa
longueur : le quai, à la gare de départ ; le voyage, qui n'a pas de lieu ;
la descente, à la gare d'arrivée. Et chaque ville est un recruteur elle
aussi, « Dans la ville voisine », présente entre les deux trains et
rencontrée par chaque visite de cette ville : rien ne s'y visite avant que
le train arrive. L'exemple montre les deux.

**Où la journée commence et finit.** Un trajet se compte entre deux visites,
et rien ne ramène le groupe le soir : la journée finirait là où se trouve la
dernière visite. `ends-at`, sur le groupe, dit où il dort, et `starts-at` où
il se réveille, un lieu pour chaque jour ou un lieu par date :

```yaml
recruiters:
  Nous:
    ends-at: {2027-12-13: Hôtel}   # le premier soir
    starts-at: {2027-12-14: Hôtel} # le second matin
```

Une visite dans un lieu ne commence alors pas avant le trajet depuis l'hôtel,
compté du début de la journée du groupe, et elle est finie le temps du trajet
de retour avant sa fin ; la journée du groupe va de la première heure où il
est disponible ce jour-là à la dernière, quelles que soient les heures
d'absence entre les deux, et une pause de la période (`breaks`) n'est pas
une absence du groupe. Les jours qui ne sont pas listés n'en ont pas : le
premier jour de l'exemple commence à la descente d'un train, et le dernier
finit dans un train. Une visite sans lieu se fait en route, et n'est
soumise à aucun des deux. Rien n'est compté entre le lieu où finit une
soirée et un autre lieu d'où part le lendemain matin : le fichier dit que
le groupe y est. Une visite qu'un tel trajet interdit à lui seul est
signalée comme telle à l'affichage du planning, à part de celles dont les
heures ne se croisent jamais. Cela vaut aussi pour un recruteur qui part
d'un bureau pour aller à ses entretiens.

**Un train ou l'autre.** Un choix (`choice`, dans `meet`) est fait par
chaque candidat pour lui-même : avec deux trains possibles, rien n'empêche
le quai d'être celui du premier et le trajet celui du second. `one-of` fait
le choix une fois pour tout le planning : parmi les recruteurs qu'il liste,
ou les groupes de recruteurs, le planning n'en rencontre qu'un au plus.

```yaml
one-of:
  - [[Train de 08:45, Dans la ville voisine dès 09:45], [Train de 10:45, Dans la ville voisine dès 11:45]]

recruiters:
  Train de 08:45:
  Train de 10:45:
  Dans la ville voisine dès 09:45:
    availability: 09:45-16:30
  Dans la ville voisine dès 11:45:
    availability: 11:45-16:30

candidates:
  Sur le quai:
    meet:
      Nous: {}
      Train de 08:45: {choice: train, availability: 08:30-08:40} # son quai
      Train de 10:45: {choice: train, availability: 10:30-10:40}
    together: true
    duration: 10m
    required: true
  Le marché:
    meet: {Nous: {}, Dans la ville voisine dès 09:45: {choice: sur place}, Dans la ville voisine dès 11:45: {choice: sur place}, Marché: {}}
    together: true
```

Chaque étape d'un train est un candidat qui rencontre l'un des deux trains,
à l'heure que ce train a pour l'étape, et chaque visite rencontre la ville
aux heures où l'un d'eux y arrive. Une entrée de `meet` peut avoir ses
propres disponibilités (`availability`), comme celle-ci : les seuls moments
où cette rencontre se tient, chaque jour ou par date, dans la limite de
celles du candidat et du recruteur, si bien que l'heure d'une étape s'écrit
une fois, sur l'étape dont c'est l'heure. Toute entrée peut en avoir, sauf
celle d'un jury, qui a les siennes, et celle d'une équipe, qui a celles de
ses membres (voir « Les heures d'une rencontre »).
[La journée entière](example/fr/trains.yaml) est un exemple, commenté ligne
par ligne.
Qui prend une étape du premier train ne prend alors aucune étape du second,
ni aucune visite à ses heures. Un choix est une
liste de deux recruteurs ou plus, ou de groupes de recruteurs (`[Premier
train, Train suivant]`), et la clé est une liste de choix. Le programme
planifie chaque combinaison, avec une part égale du temps ou des coups, et
garde le meilleur planning. Les bornes qu'il donne sont celles du fichier
sans la clé, qui valent avec elle : la clé ne fait qu'interdire des
plannings. Un recruteur est dans un seul groupe au plus, et reçoit à un
seul bureau. Un rendez-vous déjà annoncé (`-start`, avec `-fix-all` ou
`fixed: true`) est gardé : son train est alors celui de tout le planning,
et l'autre n'est pas essayé. Des rendez-vous annoncés avec les deux
trains ne peuvent pas tous être gardés : ceux du train qui en a le plus
le sont, et le programme dit lesquels il écarte.

**`required: true`** fait d'un candidat une contrainte et non plus un
objectif : le programme refuse de rendre un planning sans lui et le nomme
à la place. C'est pour ce autour de quoi la journée se construit et qui
n'a aucun intérêt propre — le train déjà réservé, les clefs rendues à
l'hôtel, la salle à libérer à dix-huit heures. Une `priority` classe ce
qu'on préfère avoir ; ceci dit qu'il n'y a rien à classer, donc un
candidat indispensable reste en dehors du décompte des candidats servis.

**`optional: true`** sur un des recruteurs de `meet` l'invite sans en
avoir besoin : `meet: {Marché: {}, Annick: {optional: true}}`. Le
candidat est complet sans lui, et la rencontre se tient avec les invités
libres à ce moment-là et sans les autres, chacun pour son propre compte.
C'est l'invité qui se joint s'il peut — une amie pendant une sortie, un
second évaluateur s'il est disponible, un manager qui passe sur
l'entretien quand sa journée le permet. Une rencontre n'est jamais
abandonnée pour un invité : elle se tient sans lui quand il ne peut pas
être là à une heure qui convient aux autres. Une fois tenue, l'invité qui
l'a manquée n'est pas redemandé : le candidat est servi, et n'est pas
dans le fichier de ce qui reste (`-rest`). Un invité coûte son temps
comme tout le monde, et `meetings` et `guest-time` sont les seuls
objectifs qui le comptent, combien de fois et combien de temps : il vient
quand l'un d'eux passe avant ceux sur le temps des recruteurs, comme
`meetings` par défaut, et jamais quand aucun des deux n'est parmi les
`objectives`, ce que `-check` signale. Un candidat dont toutes les
rencontres sont facultatives est un bonus : compté dans `meetings`,
jamais parmi les candidats servis.

Dans une visite (`together: true`), un invité peut avoir sa propre durée,
celle de la visite quand il vient : `meet: {Nous: {}, Musée: {}, Guide: {optional: true, duration: 1h30m}}`
avec `duration: 1h` fait une visite d'une heure, d'une heure et demie
avec le guide ; la plus longue ne se tient avec le guide que là où elle
tient. De même pour une alternative d'un choix (le repas qui dure plus au
marché). Une visite dure autant que sa plus longue partie présente : une
telle durée ne peut que l'allonger.

Entre deux plannings aussi bons sur tous les objectifs, celui où un invité ne quitte pas les visites du jour
pour revenir à une suivante est préféré : l'amie est avec nous au marché
et à la cathédrale, pas au marché, absente à la cathédrale et de retour
au musée. Pour l'interdire tout à fait, donnez à l'invité
`continuous: true` parmi les recruteurs : une fois parti des visites du
jour, il ne revient pas ce jour-là (il peut toujours arriver tard ou
partir tôt). Une visite qui a besoin de lui, où il n'est pas facultatif,
compte comme les autres : sans la cathédrale, l'amie qui a les billets du
musée ne peut pas être là pour le musée ; la recherche la garde avec nous,
ou absente jusqu'au musée, jamais les deux.

Chacun d'un choix peut dire où le candidat est vu quand c'est lui qui est
choisi, pour les trajets : `Déjeuner: {meet: {Nous: {}, Bistro: {choice:
déjeuner, place: Vieille ville}, Café: {choice: déjeuner, place: Ville
voisine}}, together: true}` est un déjeuner au bistro ou au café, selon ce
que permettent les trajets d'avant et d'après. Seules les alternatives d'un
choix d'un candidat ont des lieux.

## Objectifs

| Nom | Sens |
|---|---|
| `priorities` | maximise les candidats qui voient tous leurs recruteurs, niveau de priorité par niveau, le plus haut d'abord |
| `urgency` | parmi eux, préfère les candidats à qui il reste le moins de jours (voir plus bas) |
| `complete-candidates` | maximise les candidats qui voient tous leurs recruteurs, quelle que soit leur priorité |
| `guest-time` | maximise le temps que les invités (`optional: true`) passent dans les rencontres où ils viennent : un invité présent pour une longue visite compte plus qu'un autre qui passe pour une courte |
| `meetings` | maximise les rencontres tenues |
| `team-members` | maximise les membres des équipes présents aux rencontres avec elles ; en dernier par défaut quand un candidat rencontre une équipe (voir `teams`) |
| `fair-share` | répartit équitablement les rencontres entre les candidats : relève la part de ce qu'il a demandé qu'obtient le moins bien servi, puis celle du suivant, et ainsi de suite (voir plus bas) |
| `recruiter-fair-share` | la même chose entre les recruteurs : relève la part des rencontres qu'on lui a demandées qu'obtient le recruteur le moins bien servi, puis celle du suivant, et ainsi de suite (voir plus bas) |
| `recruiters` | minimise les recruteurs qui ont au moins un entretien, jour par jour : un recruteur qui vient deux jours compte deux |
| `recruiter-half-days` | minimise les demi-journées (matin, après-midi) où des recruteurs ont un entretien, sommées sur les recruteurs et les jours |
| `recruiter-places` | minimise les lieux où des recruteurs ont un entretien, jour par jour : les salles où va un membre de plusieurs jurys ; sans lieux, les jours où ils viennent |
| `recruiter-visits` | minimise les venues des recruteurs : chaque suite d'entretiens d'affilée compte une, jour par jour, donc une journée avec une pause compte deux (`recruiters` et `recruiter-breaks` additionnés : les « blocs » d'un enseignant aux soutenances) |
| `interviews` | minimise les entretiens, donc les rencontres groupées quand c'est permis |
| `recruiter-span` | minimise le temps de présence des recruteurs, du début de leur premier entretien à la fin du dernier, jour par jour |
| `recruiter-breaks` | minimise le nombre de fois où un recruteur attend entre deux entretiens d'une même journée, chaque attente comptée une fois quelle qu'en soit la durée |
| `recruiter-idle` | minimise le temps libre à l'intérieur des journées des recruteurs : du premier entretien à la fin du dernier, moins les entretiens eux-mêmes |
| `recruiter-idle-spread` | minimise l'écart entre le recruteur qui a le plus de temps libre à l'intérieur de sa journée et celui qui en a le moins, parmi ceux qui ont au moins deux entretiens ce jour-là |
| `recruiter-idle-max` | minimise le temps libre à l'intérieur de la journée du recruteur qui en a le plus, toutes ses attentes de ce jour-là ensemble : la journée où quelqu'un attend le plus |
| `recruiter-crumbs` | minimise le temps libre des recruteurs perdu en attentes trop courtes pour servir, plus courtes que `useful-break` (une heure par défaut) ; une attente plus longue ne coûte rien, et le déjeuner en coupe une en deux (`breaks` ; un trou laissé dans `day`, non) |
| `preferred-hours` | minimise les entretiens à d'autres heures que celles que préfèrent ceux qui y sont (`prefers`), un pour chacun d'eux ; en dernier par défaut quand quelqu'un préfère des heures (voir plus bas) |
| `uncovered` | minimise les entretiens où personne ne pourrait remplacer le recruteur : aucun de ses `stand-ins` n'est là et libre à ce moment (voir `-away`) |
| `busiest-day` | sur plusieurs jours : répartir les entretiens de chaque recruteur entre eux, en minimisant ceux du jour où il en a le plus, additionnés sur les recruteurs (voir plus bas) |
| `recruiter-load` | répartit le travail entre les recruteurs : minimise le temps que le recruteur le plus chargé passe en entretien, puis celui du suivant, et ainsi de suite (voir plus bas) |
| `regret` | répartit équitablement les préférences : abaisse le regret du candidat le moins bien servi, ce qu'il obtient au-dessus du mieux qu'il pouvait avoir, puis celui du suivant, et ainsi de suite (voir [Recrutement](#recrutement)) |
| `preferences` | minimise les notes que les candidats donnent à ce qu'ils obtiennent (`choose`), additionnées : 1 est la meilleure, et un choix non tenu compte sa plus mauvaise note |
| `recruiter-shortfall` | minimise les rencontres qui manquent pour amener chaque recruteur à son `min-meetings` ; en premier, il fait des minimums des règles partout où ils peuvent être tenus |
| `encounters` | maximise les paires de candidats réunies au moins une fois à une même séance, chez un recruteur qui a une `capacity` (voir [Dîners et groupes](#dîners-et-groupes)) |
| `panel-spread` | minimise l'écart entre le jury qui tient le plus d'entretiens et celui qui en tient le moins, parmi les jurys nommés (`panels`) : des journées de même longueur ; un jury que personne ne rencontre n'en tient aucun |
| `candidate-wait` | minimise l'attente des candidats entre deux entretiens d'une même journée (utile quand `max-gap` n'est pas `0`) |
| `candidate-breaks` | minimise le nombre de fois où un candidat attend entre deux entretiens d'une même journée, chaque attente comptée une fois quelle qu'en soit la durée |
| `candidate-day-end` | laisse repartir les candidats le plus tôt possible : minimise la fin du dernier entretien de chaque candidat dans la journée, comme heure du jour, additionnée sur les candidats et les jours où ils viennent ; favorise le matin quand un candidat peut venir l'une ou l'autre demi-journée |
| `candidate-stay` | fait rester les candidats le moins longtemps possible : minimise le temps depuis leur arrivée, à l'ouverture de leur demi-journée ou plus tard s'ils ne sont libres que plus tard, jusqu'à la fin de leur dernier entretien, additionné sur les candidats et les jours où ils viennent (pour des candidats qui arrivent tous à l'ouverture) |
| `earliest` | place les entretiens le plus tôt possible dans la période |
| `day-end` | finit chaque journée le plus tôt possible : réduit la fin du dernier entretien du jour, additionnée sur les jours avec entretiens |
| `span` | termine le plus tôt possible : minimise le temps entre le début du premier entretien et la fin du dernier, sur toute la période, nuits comprises |
| `changes` | garde à leur place les entretiens du planning de `-start` : minimise ceux que le nouveau planning déplace ou annule (voir *Bouger le moins possible*) |
| `changed-agendas` | minimise les personnes dont l'agenda n'est plus celui du planning de `-start` : un entretien déplacé, annulé ou ajouté (voir *Bouger le moins possible*) |

L'optimisation est **lexicographique** : un planning est meilleur qu'un autre
s'il fait mieux sur le premier objectif, ou aussi bien sur le premier et
mieux sur le deuxième, et ainsi de suite. Aucun poids à régler. L'ordre par
défaut est `priorities, urgency, meetings, recruiters, recruiter-half-days,
interviews, recruiter-span`, et la clé `objectives` le change.

`priorities` vaut un objectif par priorité des candidats : d'abord les
candidats de plus haute priorité qui voient tous leurs recruteurs, puis ceux
de la priorité suivante, et ainsi de suite. Un candidat passe donc avant
n'importe quel nombre de candidats de priorité inférieure, même quand les
servir permettrait de voir plus de monde : un candidat de priorité 2 qui doit
voir quatre recruteurs peut coûter trois candidats de priorité 1. Sans
priorités, c'est le nombre de candidats qui voient tous leurs recruteurs.

`urgency` regarde les **jours restants** de chaque candidat : les dates
ouvrées du fichier, à partir du premier jour planifié (ou de `not-before`),
où le candidat et tous ses recruteurs sont disponibles. Un candidat à son
dernier jour passe avant n'importe quel nombre de candidats à qui il reste
deux jours, et ainsi de suite ; quelqu'un disponible tous les jours n'est
jamais urgent. Placé après `priorities`, il ne coûte jamais un candidat : le
nombre de candidats vus reste le plus haut possible, et `urgency` choisit
seulement lesquels, pour que le candidat qui ne peut venir qu'à une date ne
soit pas sacrifié à celui qui en a d'autres.
Les jours restants ne comptent que les dates (on ne vérifie pas que tout le
monde est libre en même temps ce jour-là), et la commande les affiche en
`last day`, `2 days left`… Une rencontre dont les heures propres sont
données par date n'est là qu'à ses dates, comme une personne, et un jury
rencontré par son nom n'est là qu'aux dates de ses séances, une équipe
à celles où les membres dont elle a besoin sont là. Un choix limite
le candidat quand trop peu de ses alternatives sont là tous les jours pour
le nombre demandé : entre un train à date et un bus tous les jours, il n'est
pas urgent pour autant. Un candidat à qui il ne
reste aucune date ne l'est pas non plus : personne ne peut le servir.

`fair-share` répartit les rencontres entre les candidats, **les moins bien
servis d'abord** : la part des rencontres qu'il a demandées qu'obtient un
candidat (une équipe, un choix et un invité comptent chacun pour une, comme
dans `meetings`) est relevée pour celui qui en a le moins, puis pour le
suivant, et ainsi de suite — le minimax lexicographique de l'allocation
équitable. Un candidat qui obtient la moitié de ce qu'il a demandé passe
avant n'importe quel nombre de candidats à qui il ne manque qu'une
rencontre, même quand cela coûte des rencontres. Si Rose n'est là qu'une
heure, qu'Anne demande Rose et Victor et Bruno seulement Rose, `meetings` se
contente aussi bien de donner Rose à Anne, qui a alors tout ce qu'elle a
demandé, et Bruno rien ; `fair-share` la donne à Bruno. Un candidat est
servi en entier ou pas du tout, donc les parts ne diffèrent que par les
rencontres facultatives : invités, rencontres facultatives avec une équipe,
et surtout un forum où toutes les rencontres sont `optional: true` ; sans
aucune, `-check` dit qu'il ne change rien. La sortie le résume sur une
ligne, les candidats par part obtenue, la plus petite d'abord, sans celles
que personne n'a ni celles qui suivent la troisième : `fair-share   1/3: 2,
1/2: 5, all: 14`. Une part est prouvée quand aucun planning n'y laisse
moins de candidats : quand chacun obtient le plus qu'il pourrait seul, ou
le partage le plus égal qui soit des rencontres demandées, les horaires
mis de côté, chaque candidat dans les limites de son temps, chaque
recruteur des siennes et les salles de leur nombre, une séance prenant
une salle quel que soit le nombre de ceux qui y siègent (d'après les
flots lexicographiquement optimaux de Megiddo, 1974, et de Fujishige,
1980 ; en rencontres entières, par allocation marginale, Federgruen &
Groenevelt, 1986). Un forum aux salles peu nombreuses est prouvé ainsi.
Dans un grand forum, chaque mouvement de la recherche prend plus de temps
avec lui.

`recruiter-fair-share` fait de même **entre les recruteurs** : la part des
rencontres demandées à un recruteur qui sont tenues, relevée pour celui qui
en a le moins, puis pour le suivant. Une rencontre est demandée à un
recruteur quand une demande le nomme, comme invité aussi ; celle d'une
organisation compte une fois, quel que soit le délégué qui la tient. Un
choix (`[Sam, Tom]`) et une équipe sont demandés à celui d'entre eux qui
vient, et les membres d'un jury qui l'accompagnent (`with`) sont amenés
plutôt que demandés : ils ne comptent pour personne, et quand rien d'autre
n'est demandé, `-check` dit qu'il ne compte rien. Là où `fair-share` ne
répartit que les rencontres facultatives, celui-ci répartit **les pertes
quand tous les candidats ne tiennent pas** : entre les façons de laisser
dix candidats de côté, `complete-candidates` ne voit pas de différence, et
`recruiter-fair-share` choisit celle qui répartit la perte entre les
recruteurs, plutôt que de laisser à l'un d'eux une demi-journée vide. Placé
après `complete-candidates`, il choisit parmi les plannings qui en
reçoivent autant ; avant, il peut en recevoir moins pour mieux répartir. La
sortie le résume de la même façon, les recruteurs par part obtenue :
`recruiter-fair-share   3/4: 1, all: 5`, et elle est prouvée de la même
façon, le temps des candidats et les salles bornant ce que chaque
recruteur peut tenir.

`recruiter-load` répartit **le travail**, là où `recruiter-fair-share`
répartit les rencontres demandées : il raccourcit le temps que le recruteur
le plus chargé passe en entretien, puis celui du suivant, et ainsi de suite
jusqu'au moins chargé. Il départage les plannings là où l'on peut choisir
qui fait le travail : un candidat qui demande `[Sam, Tom]` va vers celui
des deux qui a le moins à faire, une équipe dont un membre suffit envoie le
moins chargé, et quand tous les candidats ne tiennent pas, parmi les façons
d'en recevoir autant, il prend celle qui épargne les recruteurs les plus
occupés. La charge d'un recruteur est le temps que prennent ses entretiens
sur toute la période, comme invité ou dans un jury comme les autres ; une
séance de plusieurs candidats (`capacity`) compte son temps une seule fois.
Le temps de présence d'un recruteur ne compte pas : une heure d'entretien
est une heure, pour celui qui est venu le matin comme pour celui qui reste
toute la journée, et c'est `recruiter-min-gap` qui empêche de remplir une
journée courte. Chaque entretien est une charge, donc il se place **après**
les objectifs qui font tenir les rencontres :

```yaml
objectives: [complete-candidates, meetings, recruiter-load]
```

Avant eux, le planning le plus léger est celui qui ne tient rien, et
`-check` le dit. La sortie montre les recruteurs par charge, le plus chargé
d'abord : `recruiter-load   2h00: 1, 1h30: 3` se lit un recruteur avec deux
heures d'entretiens et trois avec une heure et demie. La ligne est prouvée
quand les objectifs qui la précèdent le sont et que les charges sont les
plus légères possibles : à chaque recruteur le travail que personne d'autre
ne peut faire, et le travail que plusieurs peuvent faire réparti aussi
également que possible, horaires mis à part (un semi-couplage optimal :
Harvey et al., 2006). Là où les horaires gênent cette répartition, ou
lorsqu'il faudrait couper un entretien entre deux recruteurs, entre autres
cas où la borne n'est pas atteinte, les charges peuvent être les meilleures
qui soient sans que la ligne le dise : elle affiche `not proven`.

Dans [example/fr/assessors.yaml](example/fr/assessors.yaml), neuf candidats
rencontrent chacun le manager et un évaluateur parmi trois, et rien n'y
empêche la recherche d'en donner six à l'un et aucun à un autre, si les
journées en sont plus courtes. Avec `recruiter-load` après `priorities`,
chaque évaluateur en reçoit trois : `recruiter-load   4h30: 1, 2h15: 3`, le
manager que tout le monde rencontre, puis les trois évaluateurs — et
`proven optimal` : neuf entretiens pour trois évaluateurs, c'est trois
chacun au mieux.

`candidate-wait` et `recruiter-span` comptent du temps ; `candidate-breaks`
et `recruiter-breaks` comptent des **fois**. Un trou de trois heures est une
pause et trois heures d'attente ; trois trous d'une heure sont trois pauses
et les mêmes trois heures. Choisir laquelle minimiser est un vrai choix :
qui est venu pour la journée préfère une longue pause à trois renvois, et
qui est venu pour une heure préfère attendre moins au total. Les deux
mesures classent ces journées en sens inverse, et c'est pourquoi les deux
existent. Une pause compte une fois quelle qu'en soit la durée, et des
entretiens qui s'enchaînent sans rien entre eux ne sont pas une pause.

`recruiter-idle-spread` parle du partage et non du total : il vaut zéro
quand personne n'attend, et zéro tout autant quand tout le monde attend une
heure. C'est son sens et non un défaut, mais c'est pourquoi il a rarement le
dernier mot : placez `recruiter-idle` après lui, et parmi les journées aussi
bien partagées la recherche garde celle où l'on attend le moins au total.

```yaml
objectives: [meetings, recruiter-idle-spread, recruiter-idle]
```

`recruiter-idle-max` est l'autre façon d'être équitable, et celle qu'il
faut quand personne ne doit rester en plan longtemps : il regarde la
journée où un recruteur attend le plus, et raccourcit cette attente —
toutes les attentes de ce jour-là ensemble, pas la plus longue d'entre
elles : deux attentes d'une demi-heure comptent comme une d'une heure. Faire
attendre quelqu'un davantage ne l'améliore jamais, alors que l'écart est
aussi content quand celui qui attendait le moins attend plus : un jour où
un recruteur ne peut pas éviter deux heures d'attente, le plus petit écart
fait attendre les autres deux heures aussi, et la plus petite des pires
journées d'attente les laisse tranquilles. Il ne voit que la pire journée :
`recruiter-idle` va donc après lui, ici aussi.

```yaml
objectives: [meetings, recruiter-idle-max, recruiter-idle]
```

`recruiter-crumbs` est pour les recruteurs qui ont autre chose à faire : une
demi-heure entre deux entretiens est perdue, deux heures d'un seul tenant ne
le sont pas. Il compte le temps des attentes plus courtes que
`useful-break`, une heure par défaut, et rien pour les autres : une attente
inévitable s'allonge jusqu'à pouvoir servir, ou disparaît. Il ne dit rien des
longues, donc `recruiter-idle` vient après lui.

```yaml
useful-break: 1h30
objectives: [meetings, recruiter-crumbs, recruiter-idle]
```

`preferred-hours` est pour ceux qui sont libres toute la journée et préfèrent
venir le matin. Leur `availability` est une règle, `prefers` un souhait : chaque
entretien compte un pour chacun de ceux qui y sont et l'auraient préféré à une
autre heure, et le planning dit qui, pour qu'on puisse leur en dire un mot. Un
entretien à moitié dans ces heures est en dehors. Données par date, les heures
préférées sont celles-là seules : les autres jours, aucune ne l'est. `none` veut
dire sans préférence. Un recruteur qui reçoit plusieurs candidats à la fois
compte une fois pour chacun.

```yaml
objectives: [meetings, preferred-hours, recruiter-span]
recruiters:
  Ada: {prefers: 09:00-12:00}
candidates:
  Zoe: {meet: [Ada], prefers: 14:00-17:00}
```

Sans `objectives`, il vient en dernier dès que quelqu'un préfère des heures : les
souhaits sont exaucés tant qu'ils ne coûtent rien d'autre. Placez-le plus haut,
mais après `meetings` (et `guest-time` ou `team-members`, sinon quelqu'un qui peut
s'abstenir ne vient pas plutôt que de venir à une autre heure), pour qu'ils
pèsent plus que les journées des recruteurs. Dans un fichier qui a ses
`objectives`, ajoutez-le, ou rien n'est fait pour les souhaits.
Quand on ne peut pas faire mieux, c'est souvent prouvé : si Ada préfère le matin et
Zoe l'après-midi, l'un des deux souhaits n'est pas exaucé, et douze entretiens ne
tiennent pas dans une matinée.

`busiest-day` est pour une période de plusieurs jours : dix entretiens sur une
semaine, c'est deux par jour plutôt que huit le lundi. Il compte les entretiens
que chaque recruteur tient le jour où il en a le plus. Et `max-per-day`, sur un
recruteur ou un candidat, est la règle : jamais plus, quoi qu'il en coûte. Par
défaut, les entretiens d'un candidat se suivent : pour qu'ils soient sur plusieurs
jours, laissez passer du temps entre eux (`max-gap`).

```yaml
from: 2026-11-02
to: 2026-11-06
max-gap: unlimited
objectives: [meetings, busiest-day, recruiter-span]
recruiters:
  Ada: {max-per-day: 4}
  Bob:
  Cid:
candidates:
  Zoe: {meet: [Ada, Bob, Cid], max-per-day: 1}
```

Il va à l'encontre de `recruiters` et de `recruiter-half-days`, qui rassemblent les
entretiens sur peu de jours : le premier de la liste l'emporte. Pour éloigner les
jours d'un candidat, donnez un `min-gap` en jours (`2d`).

`recruiter-idle` lui-même est `recruiter-span` moins les entretiens, qui
sont les mêmes où qu'on les place : les deux classent les plannings pareil
tant que les mêmes entretiens ont lieu, et ne se séparent que lorsqu'un
candidat n'est pas servi ou qu'un entretien commun en réunit deux. Prenez
`recruiter-span` sauf si c'est bien le temps libre que vous voulez compter.

La **pause du déjeuner** sépare le matin de l'après-midi : avec plusieurs
pauses, la plus longue ; sans pause, midi. Un recruteur qui n'a d'entretiens
qu'avant le déjeuner compte une demi-journée, des deux côtés deux.

L'ordre change le résultat. Comme toutes les rencontres d'un candidat ont
lieu dans la période, `meetings` en premier favorise les candidats qui
doivent voir beaucoup de recruteurs, `complete-candidates` en premier ceux
qui en voient peu.

### Un ordre pour votre cas

L'ordre par défaut convient à une journée de recrutement : le plus de
candidats possible, puis le moins de recruteurs mobilisés, puis des
journées compactes. C'est un choix, et pas toujours le vôtre. Sur le jury
de sélection de [example/fr/panel.yaml](example/fr/panel.yaml), il tient
les 24 rencontres avec 8 journées de recruteurs, qui passent alors dix
heures et demie à attendre entre deux entretiens. Demandez l'attente avant
les journées,

```yaml
objectives: [priorities, urgency, meetings, recruiter-idle, recruiters, recruiter-half-days, interviews, recruiter-span]
```

et une journée de recruteur de plus achète des journées où personne
n'attend : 9 journées, aucun temps libre entre deux entretiens, et 19 h 30
de présence au lieu de 30 h. Aucun des deux plannings n'est le meilleur.
C'est à vous de dire ce qui coûte le plus, la journée d'un recruteur ou
l'attente de tous, et l'ordre est la façon de le dire.

Ce qu'un ordre ne peut pas faire, c'est placer, avant les objectifs qui
font tenir les rencontres, un objectif auquel le premier entretien coûte :
`interviews`, `recruiters`, `recruiter-half-days`, `recruiter-places`,
`recruiter-visits`, `recruiter-span`, `recruiter-load`, `candidate-stay`,
`candidate-day-end`, `earliest`, `day-end` ou `span`. Aucun planning ne fait
mieux, pour l'un d'eux, que celui qui ne tient rien : rien n'est donc tenu,
et `-check` le dit. Les attentes, les coupures et le temps libre sont une
autre affaire : des entretiens tenus à la suite ne leur coûtent rien, et
`recruiter-idle` avant les journées, ci-dessus, demande exactement cela.
Quand seuls `guest-time`, `team-members` ou `recruiter-fair-share` précèdent
l'un des douze, ils font venir ceux qui ont un invité, une équipe ou un
recruteur demandé par son nom, et `-check` compte les candidats que rien ne
demande : ils ne sont rencontrés que là où cela ne coûte rien.

Quand l'attente doit être partagée équitablement, il y a deux façons de
l'entendre : `recruiter-idle-max` raccourcit la pire journée d'attente et ne
fait jamais attendre personne davantage, `recruiter-idle-spread` égalise
les attentes et fait attendre plus ceux qui attendent peu quand c'est ce
qui les égalise. Sauf si l'égalité des attentes est le but, prenez le
premier.

Une séance de recrutement par demi-journées est un autre cas. Les
recruteurs sont là le matin, l'après-midi ou les deux : ce ne sont pas
leurs journées qu'il y a à ménager. Les candidats viennent pour une
demi-journée et arrivent tous à l'ouverture : le temps que chacun passe
sur place va de l'ouverture à la fin de son dernier entretien. Sur
[example/fr/session.yaml](example/fr/session.yaml), l'ordre par défaut
tient les 28 rencontres et les candidats repartent à 13 h 20 en moyenne,
matin et après-midi confondus. Demandez-les d'abord,

```yaml
objectives: [meetings, candidate-day-end, recruiter-span]
```

et ils repartent à 13 h 02, 18 minutes plus tôt chacun, tandis que les
recruteurs passent à eux tous deux heures de plus entre leur
premier entretien et leur dernier, 21 h 30 au lieu de 19 h 30. `earliest` n'est pas
la même demande : il compte la fin de chaque entretien, le dernier d'un
candidat comme les autres, alors que `candidate-day-end` ne compte que le
moment où chaque candidat a fini ; à sa place, les candidats repartent à
13 h 05. Et quand chaque candidat est convoqué pour son premier entretien
plutôt que pour l'ouverture, c'est le temps entre deux entretiens qu'il
passe à attendre : `candidate-wait` est alors celui qu'il faut mettre là.

Ici, la demi-journée de chaque candidat est fixée. Quand un candidat peut
venir le matin ou l'après-midi, `candidate-day-end` lit la fin de sa
journée sur l'horloge, et le matin l'emporte : repartir à dix heures et
demie compte quatre heures de moins que repartir à quatorze heures trente,
alors que les deux sont restés aussi longtemps. `candidate-stay` compte ce
qu'ils restent, depuis leur arrivée (l'ouverture de leur demi-journée, ou
plus tard s'ils ne sont libres que plus tard) jusqu'à la fin de leur
dernier entretien : `[meetings, candidate-stay, recruiter-span]`. Sur
l'exemple, où les deux reviennent au même, les candidats restent 2h02 en
moyenne et les recruteurs 21 h 30 à eux tous. Avec les demi-journées, la
sortie dit quand repartent les candidats de chacune : `leave at 13:02 on
average (morning 10:32, afternoon 15:32)`.

## Suivre, arrêter et reprendre

- **Combien de candidats, ou de rencontres, les heures permettent.** Chaque
  entretien prend du temps à un recruteur, donc aucun planning ne sert plus de candidats que
  ce que les plus courts d'entre eux font tenir dans les heures
  disponibles. Le programme le calcule et l'affiche à côté du compte :
  `147/200, at most 154`. Il ignore l'ordre des entretiens, ce qui en fait
  une borne et non un planning, et c'est la seule chose qui dise si une
  réponse est bonne sur une journée où la demande dépasse les heures. Il
  compte aussi les heures de chaque recruteur : si tout le monde doit voir
  Alice, présente deux heures, quatre entretiens d'une demi-heure avec elle,
  c'est tout ce que la journée peut tenir, si libres que soient les autres.
  Et il compte ensemble celles de tous les gens très demandés : un candidat
  qui a besoin d'Alice et de Bob prend du temps aux deux à la fois. Là où le
  compte l'atteint, la réponse est prouvée sans rien énumérer, et la
  recherche passe aux objectifs qui suivent. `-check` le dit avant de
  planifier quoi que ce soit, avec les noms de ceux qu'on demande plus qu'ils
  ne peuvent :

  ```text
  There is not enough time for everybody. Whatever the schedule, at most:

    meetings: 320 of 326

  Asked for more time than they have:

    R12: 9h asked, room for 8h
    R01: 8h30 asked, room for 8h
  ```

  Au plus 320 rencontres sur 326 ; R12 est demandé neuf heures et peut en
  donner huit. Une heure de plus de chacun des deux, ou quelques demandes de
  moins, et tout le monde tient peut-être : peut-être, car l'ordre des
  entretiens est laissé de côté là aussi. La place compte des entretiens
  entiers : cinquante minutes en tiennent un d'une demi-heure.
- **Suivre** : `-progress` affiche les objectifs à chaque amélioration, avec
  le temps écoulé, et à la fin ceux du planning rendu, quand ce n'est pas le
  dernier affiché. `-progress-json` affiche la même chose en un objet JSON
  par ligne, pour un programme : `{"seconds":4.7,"iterations":812345,
  "scores":[{"objective":"day-end","label":"day-end","value":1283,
  "unit":"minutes","direction":"min","proven":false}]}`. C'est ce que lit la
  démo pour tracer ses courbes. `fair-share` y est un seul score, la plus
  petite part qu'obtient un candidat, avec l'unité `"percent"`, et
  `recruiter-fair-share` la plus petite part qu'obtient un recruteur ;
  `recruiter-load` est un seul score aussi, le temps du recruteur le plus
  chargé, en minutes.
  Quand une recherche raccourcit son historique (`history-share`, plus
  bas), les deux le disent, une fois par recherche de chaque worker : deux
  quand la pause des candidats rend la grille plus fine (la grille plus
  grossière, puis la plus fine), une par combinaison de `one-of`. Avec
  `history-share: 0.02`, `-progress` affiche
  ```
      0.1 s  history 1000 -> 350 moves (worker 1): 875 moves made, some 17498 expected at that pace
  ```
  et `-progress-json` un objet sans `scores`,
  ```
  {"seconds":0.1,"history":{"from":1000,"to":350,"made":875,"expected":17498,"worker":1}}
  ```
  L'historique du deuxième worker (ils se comptent à partir de `0`) passe
  de mille coups à 350, la part des 17 498 coups qu'il compte faire au
  rythme des 875 qu'il a faits. Les
  coups sont ceux de la recherche qui raccourcit, et le temps celui de
  toute la recherche, comme pour une amélioration. Une recherche à qui
  ses coups sont donnés (`-iterations 5000`) le dit avant le premier :
  `history 1000 -> 100 moves (worker 0): 5000 moves given`, avec
  `"made":0`, `"expected":5000` et `"given":true` dans l'objet. Un
  programme qui lit
  ces lignes prend celles qui ont `scores` pour les améliorations, comme
  le fait la démo.
  Les deux vont sur la sortie d'erreur, donc le planning de la sortie
  standard reste propre.
- **Mesurer les mouvements** : `-moves` affiche, une fois la recherche
  finie, ce qu'a fait chaque sorte de mouvement essayée, en additionnant
  les workers : combien ont été essayés (`tried`), faits (ils ont changé le
  planning, même si une règle sur plusieurs candidats les reprend ensuite ;
  une ruine toujours, `made`), gardés par la recherche (`kept`), gardés et
  meilleurs que le planning d'avant (`better`), et combien ont donné un
  nouveau meilleur planning, au worker qui les a faits (`best`). Une sorte que le problème n'appelle pas n'est
  jamais essayée, et n'est pas affichée ; sur `example/jobfair.yaml`, avec
  `-seed 1 -workers 2 -iterations 20000` :
  ```
  move            tried       made       kept     better       best
  kempe            3952       3952       3952          0          0
  swap             7212       7212       3462        103          2
  reassign        14354      11248      11248        458         10
  chain            5252        270        270        270          3
  retime           8093       8093       8093          0          0
  wave             5694       5142       5142          3          0
  ruin             4083       4083       2717          7          1
  ```
  Cela va aussi sur la sortie d'erreur, et ne change rien à la recherche.
  Sous le tableau vient une ligne par historique raccourci
  (`history-share`), comme l'affiche `-progress`, sans le temps.
- **Profils des mouvements** : un profil, c'est la façon dont la recherche
  cherche — quels mouvements elle tire, à quelle fréquence, comment elle
  accepte, secoue et reconstruit —, jamais ce que le planning doit
  respecter. Sans profil, la recherche suit le profil `default`.
  `-move-profile` choisit un profil intégré (seulement `default` pour le moment), et
  `-move-profile-file` en lit un dans un fichier, qui ne change que les
  réglages qu'il donne sur sa `base` (`default` si elle n'est pas dite) :
  ```yaml
  base: default
  name: steady      # sinon le nom du fichier
  retime: 0         # une part, de 0 à 1 ; négatif : la recherche choisit
  wave: 0           # des reconstructions ; négatif : la recherche choisit
  exact: 0.05       # des parts, de 0 à 1
  kempe: 0
  kempe-pairs: 0.8  # à la place de kempe pour des rencontres de deux recruteurs à la fois, de même durée, le même jour, une fois prouvés les objectifs de tête qui portent sur qui est reçu ; 0, ou kempe à 0 : pas de changement
  swap: 0.2
  reassign: 0.5     # de ce que laissent les échanges
  chain: 0.3        # de ce que laissent les échanges et réaffectations
  recompose: 8      # un mouvement sur 8 ; 0 : jamais
  cut-from: 8       # 0 : pas de coupes
  history: 1000     # coups de l'historique d'acceptation tardive
  stall: 20000      # coups sans nouveau meilleur avant une secousse…
  shake: 3          # …de 3 coups gardés quoi qu'ils coûtent
  noise: 8          # un candidat sur 8 remis au hasard ; 0 : jamais
  ruin: 20          # le plus de candidats qu'une ruine au hasard retire
  long-start: false # true : partir comme si toute rencontre durait la plus longue
  grow-start: false # true : partir de la moitié des candidats, puis de la moitié du reste
  compound: 0       # une part, de 0 à 1, de ce que laissent les coups ci-dessus : un candidat écarté entre là où un autre lui cède la place
  block: 0          # une part, de 0 à 1, de ce que laissent les coups ci-dessus : des entretiens qui se touchent se déplacent ensemble
  history-share: 0.03 # une part, de 0 à 1, des coups d'une recherche : son historique n'est pas plus long ; 0 : pas de part
  go-back: 3        # combien de fois la recherche revient à son meilleur planning en chemin ; 0 : jamais
  deviation: 0.2    # une part, de 0 à 1 : de combien la recherche s'écarte de son meilleur planning quand il est au mieux sur le premier objectif ; 0 : selon son historique
  ```
  `-exact`, `-kempe`, `-cut-from` et `-retime`, quand ils sont donnés,
  passent par-dessus le profil. Avec `-moves`, qui montre ce qu'a fait
  chaque sorte de mouvement, c'est le moyen de voir si un type de problème
  appelle d'autres mouvements. Une sorte qui ne rend jamais le planning
  meilleur peut rester nécessaire : elle déplace la recherche à score égal,
  pour que les autres l'améliorent. Seule une mesure sur des graines
  appariées le dit.

  `kempe-pairs` est la part des échanges de deux heures sur les problèmes
  faits de rencontres de deux recruteurs, comme dans un forum d'affaires :
  chaque candidat représente une rencontre, avec deux recruteurs à la fois
  (`together`), sans choix ni équipe, et toutes les rencontres ont la même
  durée, le même jour. Les rencontres sont alors les arêtes d'un graphe, les
  recruteurs ses sommets et les heures les couleurs des arêtes, et un échange
  est la façon de changer un coloriage sans le défaire. Un échange ne fait
  entrer personne : cette part prend donc la place de `kempe` une fois que les
  objectifs qui ne regardent que qui est reçu, jusqu'au premier qui regarde
  les heures, sont prouvés au mieux : un avec `[meetings, recruiter-breaks]`,
  deux avec `[recruiter-shortfall, meetings, recruiter-breaks]`, et ainsi de
  suite. Ailleurs un échange vaut moins : avec un recruteur par rencontre et
  une rencontre par candidat, il déplace un entretien ou en échange deux,
  avec trois recruteurs il emporte la plupart des entretiens des deux
  heures, et il ne passe jamais d'un jour à l'autre, ni ne change qui est
  rencontré. Une seule rencontre d'une autre sorte, plus longue ou à trois,
  laisse tout le problème à `kempe`. Cela fait partie du profil par défaut
  depuis la 0.83.0, et `-kempe`, quand il est donné, passe par-dessus.

  `long-start` est fait pour les problèmes dont les rencontres ne durent pas
  toutes pareil. Partant d'un planning vide, la recherche place d'abord
  chaque candidat comme si chaque rencontre durait autant que la plus
  longue, puis rend aux rencontres leur vraie durée : dans l'ordre habituel
  de sa construction, un candidat garde les débuts ainsi trouvés ou, quand
  ses entretiens sont alors trop espacés pour `max-gap`, voit chacun avancé
  au plus tard que cette attente permet, le même jour ; celui dont le plan
  ne tient d'aucune des deux façons est placé comme d'habitude, à son tour,
  et les candidats `required` aussi, en premier. Cela ne
  change rien quand toutes les rencontres durent pareil, ni quand la
  recherche garde un entretien d'un planning dont elle repart (`-start`),
  fixé ou non.
  Sur les problèmes où il a été mesuré, il n'a pas donné de meilleurs
  plannings que le départ habituel dans le même temps, et de moins bons là
  où tout tient et où les attentes sont libres : c'est un réglage à essayer
  sur vos propres problèmes, sur des graines appariées, pas un profil
  intégré.

  `grow-start` est fait pour les problèmes de vingt candidats ou plus.
  Partant d'un planning vide, la recherche place la première moitié des
  candidats, dans l'ordre habituel de sa construction, et les déplace seuls
  le temps d'une étape, les autres étant tenus à l'écart ; la moitié de
  ceux-là entre alors en jeu, chacun à la première place trouvée, pour une
  autre étape, et ainsi de suite, tous dès que moins d'un dixième des
  candidats est à l'écart. Les étapes prennent le premier quart du budget,
  celui de `-iterations` ou de `-timeout`, partagé également entre elles ;
  celui de la première phase de la recherche quand elle en a plusieurs (une
  pause plus courte que les entretiens, une replanification). Une étape
  finit plus tôt quand rien ne s'améliore le temps de `-patience`.
  `-progress` n'affiche rien avant que tout le monde soit en jeu, ce qui
  est fait avant la fin de la recherche, quoi qui l'arrête. Cela ne change
  rien avec moins de candidats, ni quand la recherche garde un entretien
  d'un planning dont elle repart ; là où il s'applique, `long-start` n'est
  pas fait.
  Sur les problèmes où il a été mesuré, dans le même temps, il n'a pas
  donné de meilleurs plannings que le départ habituel, et de moins bons sur
  certains de taille moyenne : le quart du temps passé sur une partie des
  candidats n'a pas été rattrapé. C'est là aussi un réglage à essayer sur
  vos propres problèmes, pas un profil intégré.
  `compound` est fait pour les problèmes avec des choix qui laissent des
  candidats de côté. Sur sa part de ce que laissent les coups ci-dessus, un
  candidat écarté entre là où un autre lui cède la place : un autre
  candidat, qui tient par un choix un entretien avec un recruteur dont le
  premier a besoin, rencontre à la place un autre recruteur de ce choix, à
  la même heure quand celui-ci est libre alors, à une autre sinon, et le
  premier prend la place, avec tout ce qu'il lui faut. Là où aucune
  insertion ne place le candidat, aucune des deux moitiés n'est un coup
  que la recherche fait seule ; le coup ne regarde pas si une insertion
  suffirait.
  `-moves` le compte sous le nom `compound`. Sur les problèmes où il a été
  mesuré, à temps égal, il n'a donné des plannings ni meilleurs ni moins
  bons que la recherche sans lui. C'est un réglage à essayer sur vos
  propres problèmes, et il ne fait pas partie du profil par défaut.

  `block` déplace ensemble des entretiens qui se touchent : chacun commence
  quand le précédent finit, pour quelqu'un qu'ils partagent, et ils
  avancent ou reculent d'autant, sans qu'une attente s'ouvre entre eux. Le
  premier déplacé seul en ouvrirait une. Sur sa part de ce que laissent les
  coups ci-dessus, il essaie toutes les autres heures de la journée pour un
  tel bloc, ou pour ceux de ses entretiens qui viennent avant l'un d'eux ou
  après. `-moves` le compte sous le nom `block`. Sur les problèmes où il a
  été mesuré, à temps égal, il n'a donné des plannings ni meilleurs ni moins
  bons que la recherche sans lui : c'est aussi un réglage à essayer, et il
  ne fait pas partie du profil par défaut.

  `go-back` fait revenir chaque recherche à son meilleur planning en
  chemin, à parts égales de ses coups ou de son temps (sans `-iterations` ni
  limite de temps, jamais), et oublier l'historique de l'acceptation. Garder
  un coup qui n'est pas moins bon que le planning d'il y a un moment, c'est
  ainsi que la recherche sort d'une impasse, et ainsi aussi qu'elle
  s'éloigne du meilleur planning trouvé, pour de bon quand le temps est
  court. Après le premier retour, au quart du chemin, elle ne garde plus rien
  de moins bon que le planning auquel elle est revenue, sauf une secousse
  (`stall`), et chaque retour prend pour limite le meilleur trouvé depuis :
  elle cherche d'abord un bon endroit, puis tire le meilleur parti du meilleur.
  Une recherche qui s'arrête plus tôt, par sa patience par exemple, peut
  n'être jamais revenue. Avec `deviation`, plus bas, elle peut s'en écarter de
  nouveau un peu. Cela fait partie du profil par
  défaut depuis la 0.81.0, trois fois, avec un worker ou plusieurs, et dans
  la démo. Ce choix a été mesuré avec des graines appariées et une règle de
  décision écrite d'avance : de meilleurs plannings sur beaucoup de
  problèmes, et de moins bons sur aucun. `go-back: 0` rend la recherche
  d'avant.

  `deviation` change ce que la recherche accepte une fois que son meilleur
  planning est prouvé le meilleur possible sur le premier objectif, tout le
  monde reçu par exemple, et qu'elle y est revenue (`go-back`). Jusque-là, la
  recherche doit parfois perdre sur cet objectif pour y gagner à la fin, et
  l'historique le lui permet. Ensuite, seuls les objectifs suivants restent à
  améliorer, et elle le fait plus près de son meilleur planning : un coup est
  gardé quand il n'est pas moins bon que lui de plus d'un écart. Les objectifs
  n'ont pas d'échelle commune : l'écart n'est donc pas une quantité, mais
  l'une des 200 dernières aggravations rencontrées, d'après son rang dans
  l'ordre des objectifs. `0.2` est un cinquième d'entre elles, les plus
  légères d'abord, au début de la recherche, et diminue régulièrement jusqu'à
  rien à la fin de ses coups ou de son temps : environ 15 % quand il sert pour
  la première fois, au premier retour. Rien ne change pour une recherche dont
  le meilleur planning n'est pas prouvé le meilleur sur le premier objectif.
  Il fait partie du profil par défaut depuis la 0.82.0, mesuré comme l'a été
  `go-back` : beaucoup moins de trous sur des rencontres entre entreprises, et
  aucun problème, parmi ceux essayés, aux plannings nettement moins bons.
  `deviation: 0` rend la recherche d'avant.

  `history-share` borne l'historique de l'acceptation par une part des
  coups d'une recherche. Un coup est gardé quand le planning n'est pas
  moins bon qu'il ne l'était `history` coups plus tôt, et mille coups,
  c'est long pour une recherche qui en fait quelques milliers : elle se
  compare à son point de départ pendant une bonne part de son temps. Avec
  le réglage, l'historique est la part des coups, cent coups au moins, et
  jamais plus que `history` : une recherche qui fait assez de coups
  continue comme elle le ferait sans lui.
  Avec `-iterations`, la recherche connaît ses coups, et son historique
  en est la part dès le premier : `history-share: 0.03` et
  `-iterations 5000` font un historique de 150 coups. Rien n'est mesuré,
  et la même graine donne le même planning sur toute machine, tant que ni
  `-timeout` ni `-patience` n'arrêtent la recherche avant ses coups (la
  part est celle des coups donnés, faits ou non). Chaque recherche a la
  part de ses propres coups : la grille plus grossière et la plus fine la
  moitié chacune, chaque combinaison de `one-of` les siens. Les tours
  avant les changements d'une replanification (`changes`,
  `changed-agendas`), dont les coups leur sont propres, gardent
  `history`, et la recherche qui les suit a la part des coups qu'ils ont
  laissés.
  Avec une limite de temps et pas de `-iterations`, la recherche commence
  avec `history` puis, au vingtième de son temps et après vingt coups au
  moins, compte les coups qu'elle fera au rythme de ceux qu'elle a
  faits ; quand cette part fait moins de `history` coups, l'historique
  est refait à cette longueur, à partir du planning qu'elle a. Le temps
  est ce que `-timeout` laisse une fois le premier planning construit,
  une minute quand il n'est pas donné, que `-patience` arrête la
  recherche plus tôt ou non. Le moment où l'historique est raccourci, et
  de combien, dépendent alors du rythme que la recherche mesure : deux
  exécutions de même graine, sur la même machine aussi, ne font pas les
  mêmes coups dans une recherche que la part raccourcit.
  Il fait partie du profil par défaut depuis la 0.74.0. Il a été mesuré à
  graines appariées, avec des règles de décision écrites avant, avec une
  limite de temps de quelques secondes à une demi-minute, et avec les
  coups donnés, de quelques centaines à quinze mille environ : face à un
  historique de mille coups, il a donné de meilleurs plannings sur
  environ la moitié des problèmes, sur un tiers de ceux qui ont d'autres
  objectifs en tête, et de moins bons sur aucun. `history-share: 0` rend la
  recherche d'avant.
  `-progress`, `-progress-json` et `-moves` disent quand un historique est
  raccourci, et à combien de coups (voir *Suivre* plus haut) : une
  exécution qui n'en affiche rien a gardé `history`.
- **Arrêter** : Ctrl+C arrête le calcul et affiche le meilleur planning trouvé
  jusque-là, comme si le timeout était atteint, et écrit ses fichiers ; le
  code de sortie, 130, dit à un script que la recherche a été écourtée. Un
  second Ctrl+C tue le programme.
- **Reprendre** : avec `-out plan.yaml`, le planning est aussi écrit dans un
  fichier plan. `-start plan.yaml` repart de lui, pour qu'un calcul
  interrompu ou trop court continue plus tard. `-start` et `-out` peuvent
  désigner le même fichier, remplacé seulement à la fin :

  ```sh
  igiveyouarendezvous -timeout 10m -out plan.yaml problem.yaml
  igiveyouarendezvous -timeout 10m -start plan.yaml -out plan.yaml problem.yaml
  ```

Le fichier plan liste les candidats, chacun **figé** ou non, avec la date de
chaque entretien, et note la période du planning : partir du planning d'une
autre période est refusé.

```yaml
from: 2026-11-09
to: 2026-11-13
candidates:
  candidat A:
    fixed: true
    interviews:
      - date: 2026-11-10
        time: 08:00-09:00
        recruiters: [recruteur 2, recruteur 3]
  candidat B:
    fixed: false
    interviews:
      - date: 2026-11-12
        time: 09:00-09:30
        recruiters: [recruteur 1]
```

Un entretien qui tient une réunion ou un recruteur avec un rang dit aussi
`rank: 2` : deux réunions des mêmes personnes à deux rangs se distinguent
ainsi. Un entretien qui tient une alternative d'un choix dont une
alternative siège dans une salle à elle dit `place: Salle B`, ou
`place: ""` pour une qui n'en a pas (écrit ainsi : une valeur vide ne dit
rien des salles) : deux jurys des mêmes personnes dans deux salles se
distinguent ainsi. Dans un planning qui donne des rangs, un entretien
sans rang ne tient rien qui en ait un ; un planning sans aucun rang, comme
ceux écrits avant la 0.50, se lit par l'ordre des entretiens. Un entretien
qui tient une rencontre avec un `name` le dit, `meeting: entretien`, et le
nom décide : l'entretien tient cette rencontre, et rien d'autre. D'un
candidat dont les entretiens donnent des noms, un entretien sans nom ne
tient aucune rencontre nommée ; un nom que le fichier du problème n'a plus
se lit comme un recruteur qui n'y est plus (voir plus bas).

- **Un candidat figé** (`fixed: true`) a été convoqué : ses rendez-vous sont
  gardés exactement tels quels, et la recherche planifie autour. Les plannings
  figés sont ajoutés un par un, dans l'ordre du fichier. Un planning qui ne
  tient plus (un recruteur qui n'est plus disponible à cette heure, une
  nouvelle pause, une rencontre ajoutée ou retirée depuis, un chevauchement
  avec un planning ajouté avant…) n'est **pas** gardé : une **alerte** en tête
  de l'affichage dit pourquoi, et ce qu'est devenu le candidat, replanifié
  entièrement (nouveaux horaires, ou pas planifié dans la période). La commande
  sort alors avec le code 2, pour que la convocation soit renvoyée.
- **Un candidat non figé** peut être déplacé, ou laissé de côté. Ses
  entretiens qui ne tiennent plus sont abandonnés, chacun avec la raison, et
  le candidat est replanifié. Sur un problème inchangé, le résultat n'est
  pas pire que le départ, dès qu'il y a plus d'une poignée de coups.
- **`fixed` est obligatoire** : un candidat sans est une erreur, car oublier
  de figer un candidat convoqué déplacerait ses rendez-vous sans prévenir.
  `-out` écrit `false` pour les candidats qu'il planifie, et garde `true` pour
  les figés ; une fois les convocations envoyées, `-fix-all` fige tout le
  fichier.

**Replanifier en cours de période.** Mercredi, le candidat X a été recalé
après deux entretiens, A et B sont convoqués, C pas encore, et N arrive. Dans
le fichier plan de la semaine, A et B passent à `fixed: true` et C reste à
`fixed: false` ; dans le fichier problème, X est retiré et N ajouté. Puis,
sur la même période :

```sh
igiveyouarendezvous -start plan.yaml -not-before 2026-11-11 -out plan.yaml problem.yaml
```

Les rendez-vous de A et B restent tels quels, lundi et mardi compris ; rien
de nouveau n'est placé avant mercredi, donc C, dont l'entretien tombait
lundi, et N sont planifiés à partir de mercredi. X apparaît en alerte (code
de sortie 2) : un rappel pour annuler ses rendez-vous restants.

**Plusieurs plannings au choix.** Le meilleur planning est le meilleur sur ce
qui est écrit ; celui qui décide en sait plus. `-different 3` en donne trois,
côte à côte, avant que personne ne soit prévenu :

```
Candidate   Schedule 1    Schedule 2    Schedule 3
Alix        09:45-11:15   10:30-12:00   09:00-11:15
Basile      14:15-15:45   09:00-10:30   10:30-12:00

Objective        Schedule 1   Schedule 2   Schedule 3
meetings         20/20        20/20        20/20
recruiter-span   23h15        23h15        25h30

Schedule 2 receives 4 candidates of 6 at none of the times of schedule 1.
Schedule 3 receives 3 candidates of 6 at none of the times of those before.
```

Le premier est le meilleur trouvé. Chacun des autres sert aussi bien, sur les
objectifs qui comptent qui est servi (`priorities`, `meetings`…), et reçoit
environ la moitié des candidats, souvent plus, à aucune des heures qu'ils
avaient avant : voilà un choix, là où le deuxième meilleur planning ne fait
qu'échanger deux personnes. Ce qu'il coûte sur les autres objectifs se lit dans
le tableau. Quand aucune autre façon de servir aussi bien n'est trouvée dans le
temps donné, le programme le dit et en donne moins. Avec `-out planning.yaml`, il écrit
`planning-1.yaml`, `planning-2.yaml`… : partez de celui que vous avez choisi
pour faire son tableau, sa page ou ses agendas (`-start planning-2.yaml
-fix-all -page planning.html`). Le temps est partagé entre eux.

**Ce que vaut un rappel.** Quelqu'un se désiste d'un planning déjà annoncé.
Laissé tel quel, il a un trou ; refait, il serait peut-être meilleur, mais il
faudrait rappeler la moitié des candidats. Retirez cette personne du
fichier de problème, puis demandez ce qu'apporte chaque appel :

```sh
igiveyouarendezvous -start planning.yaml -call-back 0-3 -out nouveau.yaml probleme.yaml
```

Le programme donne le meilleur planning qu'il trouve sans rappeler personne,
puis ceux qu'un appel, deux ou trois rendent meilleurs, avec les personnes à
rappeler, leurs nouveaux rendez-vous et les anciens :

```
Nobody called back
  meetings 41, recruiter-breaks 6
  the plan: nouveau-0.yaml

1 candidate called back
  meetings 42, recruiter-breaks 5
    Alix: 09:30-10:00 with Ada, instead of 09:00-09:30 with Ada
    Dan, new: 09:00-09:30 with Ada
    to tell too, their day changes: Ada
  the plan: nouveau-1.yaml
```

Un appel qui n'apporte rien n'est pas proposé. Ceux dont les rendez-vous ne
tiennent plus, parce qu'un recruteur est absent par exemple, sont rappelés de
toute façon, et les appels que vous permettez viennent en plus. Les
recruteurs à prévenir sont ceux dont la journée n'est plus celle annoncée, y
compris celui qui perd un rendez-vous. Avec un nombre seul, `-call-back 1`, le
programme donne un seul planning, avec autant d'appels au plus. Un candidat
figé n'est jamais rappelé : écrivez `fixed: false` pour ceux que vous
acceptez d'appeler. Le temps est partagé entre les plannings de la liste.

**Le jour même, on est en retard.** Il est neuf heures dix, et l'entretien en
cours finira avec vingt minutes de retard. Qui prévenir, et de quoi ?

```sh
igiveyouarendezvous -start planning.yaml -late 20m -now "2026-11-02 09:10" -out planning.yaml probleme.yaml
```

```
Everybody: 20m late at Mon 2026-11-02 09:10

To tell:
  Emma with Ada: 09:50-10:20, instead of 09:30-10:00

The appointments told after 09:30 stay as they are.
```

Rien n'est replanifié : chacun garde les personnes qu'il devait rencontrer,
sa salle et son tour, et commence à l'heure annoncée ou, si ce n'est pas
possible, dès que ceux d'avant ont fini. Aucune autre façon de garder l'ordre
ne fait commencer quelqu'un plus tôt. Les temps libres, les pauses et les fins
de journée absorbent le retard ; un rendez-vous qui ne tient plus est listé,
avec qui sera parti à cette heure-là, et le code de sortie est 2. Un candidat
peut alors attendre entre deux entretiens plus que `max-gap` : personne n'est
déplacé pour le lui éviter. Avec un nombre de salles sans noms (`rooms: 3`),
chacun prend la première libre.

`-late-for "Bob"` : Bob seul est en retard, et ceux qui l'attendent. Quand
c'est un candidat, les autres passent avant lui si cela laisse moins de
rendez-vous de côté, ou moins de gens à prévenir ; et une séance commence sans
ceux qui arrivent en retard pour les mêmes raisons, sauf s'ils seraient trop
peu (`min-capacity`).
Sans `-now`, c'est l'heure de l'ordinateur. Quand personne n'est en entretien,
d'après le planning, c'est le prochain qui commence en retard. Le retard
augmente ? Relancez-le sur le planning qu'il vient d'écrire : tant que
l'entretien en cours est dans son heure, donnez son retard total ; ensuite, ce
qui s'ajoute à l'heure annoncée au suivant. `-csv`, `-page` et `-ics` écrivent la
nouvelle journée.

**Quelqu'un ne vient pas.** Ada est malade ce matin. Qui peut recevoir ses
candidats, aux heures qu'on leur a annoncées ? Écrivez une fois pour toutes,
dans le fichier problème, qui peut la remplacer, les premiers d'abord :

```yaml
recruiters:
  Ada: {stand-ins: [Bob, Cid]}
```

```sh
igiveyouarendezvous -start planning.yaml -away Ada -out planning.yaml probleme.yaml
```

```
Away: Ada

At the times told, with a stand-in:
  09:00-09:30 Emma with Bob, in place of Ada
  09:30-10:00 Farid with Cid, in place of Ada

Nobody can hold, to call:
  11:00-11:30 Hugo with Ada: Bob is with Ines 11:00-11:30; Cid is not available 11:00-11:30
```

Chaque rendez-vous garde son heure, sa salle et sa durée, et les remplaçants
gardent leurs propres rendez-vous : aucun candidat n'est rappelé, sauf ceux que
personne ne peut recevoir. De toutes les façons de les répartir, il prend celle
qui en tient le plus, ceux de la plus haute `priority` d'abord (et le dit s'il y
en a trop pour les essayer toutes). Un remplaçant
doit être disponible, avec son écart et ses trajets, et ne pas rencontrer déjà
le candidat. Quelqu'un que le candidat aurait pu rencontrer à la place, dans un
`choose` ou une équipe, passe avant les remplaçants ; et là où Ada n'était
qu'invitée, les autres continuent sans elle. Ce qui reste est dit, avec la
raison, et le code de sortie est 2.

`-away-on 2026-11-03`, ou `-away-on "2026-11-03 10:20-18:00"`, quand ce n'est
pas pour toute la période ; `-away Ada -away Dan` quand ils sont deux. On peut
repartir du planning écrit, avec `-late`, un autre `-away` ou une nouvelle
recherche : il dit qui est à la place de qui (`in-place-of: {Bob: Ada}`), et
les candidats gardent leurs remplaçants. Si Bob tombe malade à son tour, ceux
qui peuvent remplacer Ada peuvent prendre sa suite, et jamais Ada elle-même ce
jour-là. Redonnez à chaque fois tous les absents (`-away Bob -away Cid`) : le
planning se souvient d'Ada, pas de tous ceux qui ont tenu sa place depuis. Pour ceux que personne ne peut recevoir, écrivez dans le fichier
problème quand Ada est là, puis `-start planning.yaml -fix-all -objectives
meetings,changes` leur trouve une autre heure, et bouge le moins possible le
reste de ce qu'on leur a annoncé.

Et avant que quelqu'un soit malade, `-if-away` dit ce que ferait chaque
absence :

```
If one of them did not come, appointments held all the same, at the times told:
  Dan  0 of 4  (nobody stands in for them)
  Bob  0 of 2  (nobody stands in for them)
  Ada  2 of 3  (Bob 1, Cid 1)
```

**Personne seul à bord.** Mieux encore : faire le planning en pensant à ce
jour-là avant qu'il n'arrive. L'objectif `uncovered` garde quelqu'un de libre :
pour chaque entretien, l'un au moins des `stand-ins` du recruteur est là, et n'a pas
d'entretien à ce moment. Quand Ada et Bob se remplacent l'un l'autre, ils
reçoivent à tour de rôle plutôt qu'en même temps.

```yaml
objectives: [meetings, uncovered, recruiter-span]
recruiters:
  Ada: {stand-ins: [Bob]}
  Bob: {stand-ins: [Ada]}
```

Il compte les entretiens où personne ne le pourrait, et la sortie les nomme :
ces rendez-vous dépendent d'une seule personne. Tous ceux d'un recruteur sans
`stand-ins` aussi : ils ne sont pas comptés, et la sortie nomme ces recruteurs.
Chaque entretien compte à part, comme s'il était le seul à reprendre, avec le
`min-gap`, le `max-meetings` et le `max-per-day` des remplaçants. Pour quelqu'un d'absent toute la
journée, ou pour deux à la fois, voyez `-if-away` et `-away` : un même remplaçant
peut être demandé deux fois. Seuls les `stand-ins` comptent ici, pas les autres
personnes d'un `choose` ou d'une équipe, que `-away` demande en premier ; ni
quelqu'un qui a une `capacity` quand les salles ont des noms. Sont laissés de côté ceux qui reçoivent plusieurs
candidats à la fois, et les invités et membres d'équipe dont l'entretien se
passe ; et il ne va ni avec `travel`, ni avec `desks`. Placez-le après `meetings` : recevoir tout le monde
passe d'abord.

**Pourquoi Zoe n'est-elle pas reçue ?** Elle le demandera, et « la journée était
pleine » n'est pas une réponse :

```sh
igiveyouarendezvous -start planning.yaml -why Zoe probleme.yaml
```

```
Why Zoe is not received

Who they are to meet:
  Ada, 1h: there at the same time 09:00-10:00, but never free for 1h in a row

What would be enough, any one of these:
  - 1 candidate called back (Yan 10:00-11:00 with Ada, instead of 09:00-10:00 with Ada): Zoe 09:00-10:00 with Ada
  - Zoe there 10:00-11:00 too: Zoe 10:00-11:00 with Ada
  - Yan left out, and Zoe in their place
```

Chaque ligne suffit à elle seule, et chacune est un planning trouvé et vérifié :
personne ne bouge, sauf ceux qu'elle nomme. Elles vont de celle qui demande le
moins aux autres à celle qui demande le plus : une place qui reste ; des
candidats à rappeler, le moins trouvé ; quelqu'un présent plus longtemps, une
demi-heure d'abord, ou plusieurs quand un seul ne suffit pas ; une journée plus
longue, pour ceux qui n'ont pas donné d'heures, ou pour les autres aussi quand
personne ne suffit en restant plus longtemps dans la journée ; un recruteur au-delà de ses
`max-meetings`, ou quelqu'un au-delà de son `max-per-day` ; une salle de plus ; une attente plus longue que
`max-gap` ; et qui devrait laisser sa place. Les rendez-vous `fixed` ne bougent
jamais. Avec `-out`, le planning qui la reçoit sans laisser personne est écrit, quand
il y en a un.

Quand aucun changement ne suffit à lui seul, il donne le plus petit ensemble
trouvé de gens à rappeler et de candidats à laisser. Ce qui n'est pas listé n'a
pas été trouvé, ce qui ne prouve pas qu'il n'y en a pas. Sur un gros fichier,
cela prend quelques secondes, et davantage quand il y a des salles, qui lient
tout le monde ; `-timeout` limite ce temps, et la réponse dit quand il a
manqué : il reste alors peut-être à trouver, ou moins de gens à rappeler.

**Bouger le moins possible.** Un candidat non fixé peut bouger : sur un
problème inchangé, la recherche ne fait pas pire, passé une poignée de
coups, mais dès que quelque
chose a changé, rien ne l'empêche de déplacer tout le monde pour un planning
à peine meilleur. L'objectif `changes` compte les entretiens du planning de
`-start` que le nouveau déplace ou annule : à moins que le même candidat
voie les mêmes recruteurs du même début à la même fin, un entretien compte
un. Sa place dans l'ordre dit ce qu'il vaut. `[meetings, changes,
recruiter-span]` tient toutes les rencontres possibles, puis déplace aussi
peu d'entretiens que cela permet, et seulement ensuite raccourcit les
journées des recruteurs ; en tête, `[changes, meetings]` garde à leur place
tous les entretiens qui peuvent l'être et place les nouveaux venus autour.
Avec des objectifs avant lui, la recherche travaille d'abord sur ceux-là
seuls, par tours de 500 mouvements, jusqu'à ce qu'un tour n'apporte rien de
mieux ou que la moitié de son temps soit passée, puis repart de ce qu'elle a
trouvé avec `changes` en plus : partie de l'ancien planning, où chaque mouvement coûte un
changement, elle trouverait rarement la rencontre qui demande de déplacer
quelques entretiens. La sortie dit combien ont bougé, et au moins combien :
`changes   13 moved or cancelled, at least 2`. Sans `-start`, il ne compte
rien, et la commande le dit. Un candidat convoqué reste mieux fixé : ses
rendez-vous ne bougent pas du tout.

`changed-agendas` compte plutôt les personnes : les candidats et les
recruteurs dont l'agenda n'est plus ce qu'il était, un entretien déplacé,
annulé ou ajouté, chacun une fois quel que soit le nombre de ses entretiens
qui changent — les personnes à prévenir. Comme les entretiens ajoutés
comptent aussi, ceux d'un nouveau venu et de chaque recruteur qu'il voit, il
se place après `meetings` : avant, le meilleur planning n'ajoute rien, et la
commande le signale. Après `changes`, il répartit les mêmes changements sur
le moins de personnes possible ; avant, il prévient le moins de monde, quel
que soit le nombre d'entretiens déplacés. Avec des objectifs avant lui, la
recherche travaille d'abord sur ceux-là seuls, comme pour `changes`. La
sortie dit combien : `changed-agendas   9 people to tell, at least 2`, pour
les 13 entretiens déplacés plus haut.

## Comme bibliothèque

```go
import (
	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

f, err := config.Load("problem.yaml")             // ou config.Parse(data), YAML ou JSON
p, o, err := f.Problem("2026-11-09", "2026-11-13") // le problème et les options de cette période

ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
defer cancel()

s, err := planning.Search(ctx, p, o, planning.SearchOptions{
	Patience: 10 * time.Second,
	Workers:  runtime.NumCPU(),
	Progress: func(pr planning.Progress) { log.Println(pr.Elapsed, pr.Scores) },
})
// s.Interviews : le planning ; s.Scores : la valeur atteinte sur chaque objectif ;
// s.Unscheduled, s.Impossible : ce qui n'a pas pu être placé.

next, err := f.Next(p, s)          // le fichier problème de la période suivante
err = next.Write(w, config.YAML)   // avec ses commentaires
```

Le problème peut aussi se construire directement :

```go
p := &planning.Problem{
	Recruiters: []planning.Recruiter{{Name: "R1"}, {Name: "R2", Duration: 30 * time.Minute}, {Name: "R3"}},
	Candidates: []planning.Candidate{{Name: "A", Priority: 2}, {Name: "B"}},
	Requests: []planning.Request{
		{Candidate: 0, Recruiter: 0},
		{Candidate: 0, Recruiter: 1},
		{Candidate: 0, Recruiter: 2},
		{Candidate: 1, Recruiter: 0},
	},
	JointGroups: [][]int{{0, 1}}, // R1 et R2 peuvent recevoir ensemble, R3 seul
}

s, err := planning.Search(ctx, p, planning.Options{
	Days:   5,                 // une semaine : les heures comptent depuis le minuit de son premier jour
	Closed: []int{2},          // sans le mercredi
	Day:    []planning.Interval{{Start: 8 * time.Hour, End: 17 * time.Hour}},
	Breaks: []planning.Interval{{Start: 12 * time.Hour, End: 13*time.Hour + 30*time.Minute}},
	MinGap: planning.Gap{Days: 3}, // au moins trois jours entre deux entretiens
	MaxGap: planning.Gap{Duration: planning.NoLimit},
}, planning.SearchOptions{Patience: 10 * time.Second})
```

Le jour `d` de la période commence à `d*planning.DayLength` : un entretien
le jeudi à 9:00 commence à `3*planning.DayLength + 9*time.Hour`, et
`Interval.Day` donne son jour. `Request.Rank` donne l'ordre des rencontres,
et `Options.NotBefore` le premier jour des nouveaux entretiens.

- **Suivre** : `Progress` est appelé à chaque amélioration. En plus des
  scores, `pr.Schedule` est le planning lui-même, à afficher ou à garder.
  `Moves` est appelé une fois la recherche finie, avec ce qu'a fait chaque
  sorte de mouvement (`MoveCount`), comme l'affiche `-moves`.
  `HistoryChanged` est appelé quand une recherche raccourcit son
  historique (`Profile.HistoryShare`), avec un `HistoryChange` : quand,
  quel worker, les coups que sa recherche avait faits, ceux qu'elle compte
  alors faire en tout, et les longueurs avant et après ; pour une
  recherche à qui ses coups sont donnés (`Given`), avant le premier, avec
  les coups donnés pour ceux qu'elle compte faire.
- **Chercher autrement** : `Profile` est la façon dont la recherche cherche
  (`DefaultProfile`, `Profiles`, `ProfileNamed`) ; `config.ReadProfile`
  en lit un dans un fichier, comme `-move-profile-file`.
- **Arrêter** : `Search` s'arrête quand son contexte est terminé, et rend
  alors le meilleur planning trouvé jusque-là, sans erreur. Pour l'arrêter à
  la demande, utilisez `context.WithCancel` et appelez `cancel()`, depuis une
  autre goroutine ou depuis `Progress`.
- **Reprendre** : `SearchOptions{Start: s}` part du planning `s`, par exemple
  rendu par un `Search` précédent ou reçu par `Progress`. Les plannings des
  candidats dont des entretiens sont marqués `Fixed` sont ajoutés un par un
  et gardés tels quels, sauf s'ils ne tiennent plus. `planning.Clean` dit à
  l'avance ce qui est gardé, les plannings figés rejetés et les entretiens
  abandonnés, avec les raisons. `config.WritePlan` et `config.ReadPlan`
  enregistrent un planning et le relisent face à un problème qui a changé.
- **Priorités et urgence** : `Candidate.Priority` et `Candidate.DaysLeft`
  (calculé par `config` à partir des dates) ; `Score.Priority` et
  `Score.DaysLeft` donnent le niveau de chaque score des objectifs
  `priorities` et `urgency`.
- **Réunions** : `Candidate.Together` (tout le monde à la fois, ou rien) et
  `Candidate.Duration` (à la place des durées des recruteurs).

| Paquet | Contenu |
|---|---|
| `planning` | le problème, les options, `Search`, `Check` (vérifie un planning indépendamment), `Evaluate`, `Clean` |
| `config` | lit le fichier problème (`Load`, `Parse`, `Problem(from, to)`), écrit celui de la période suivante (`Next`, `Write`) ; écrit et lit les fichiers plan (`WritePlan`, `ReadPlan`), en YAML ou en JSON |

`planning` ne dépend que de la bibliothèque standard.

## Qualité de la recherche locale

Comparaison avec l'optimum, prouvé avec le solveur exact
[HiGHS](https://highs.dev) (qui ne fait pas partie du projet), sur des
problèmes aléatoires (1 à 4 rencontres par candidat), avec les règles par
défaut (toutes les rencontres d'un candidat le même jour, enchaînées) et les
objectifs `complete-candidates, meetings, interviews, recruiter-span` (un
ancien ordre par défaut ; sans priorités, `priorities` donne la même chose
que `complete-candidates`). Valeurs : candidats complets / rencontres /
entretiens / présence des recruteurs. Une recherche (un cœur, graine 1),
arrêtée après 30 s.

| Cas | Optimum | Recherche | Dernière amélioration |
|---|---|---|---|
| 100 × 10, matin, entretiens d'une heure | 35 / 40 / 35 / 40h00 | idem | < 0,1 s |
| 100 × 12, matin, entretiens d'une heure | 32 / 48 / 32 / 48h00 | idem | < 0,1 s |
| 100 × 10, durées et disponibilités variées | 32 / 41 / 39 / 32h30 | idem | 5 s |
| 60 × 10, durées et disponibilités variées | 31 / 56 / 42 / 35h30 | 31 / 55 / 41 / 35h45 | 3 s |
| 100 × 12, durées et disponibilités variées | 36 / 52 / 48 / 38h00 | 36 / 51 / 46 / 37h30 | 3 s |
| 60 × 10, journée 08:00-17:00 avec déjeuner | 34 / 61 / 38 / 66h00 | 34 / 61 / 38 / 67h00 | 2 s |
| 100 × 12, journée 08:00-17:00 avec déjeuner | 56 / 111 / 76 / 98h30 | 56 / 103 / 77 / 98h00 | 26 s |
| idem, 2 recherches, `-timeout 10m -patience 3m` | | 56 / 110 / 84 / 99h30 | 50 s |
| idem, attente illimitée | 56 / 111 / 76 / 98h00 | 56 / 111 / 78 / 99h00 | 6 s |

Le premier objectif est optimal dans tous les cas, en moins de 10 s.
Ailleurs, il manque en général une rencontre sur le deuxième objectif, ou une
heure de présence ; sur le cas le plus dur (une journée entière avec
déjeuner), il manque 8 rencontres sur 111 en 30 s, et 1 quand la recherche
tourne plus longtemps.

Les tests vérifient aussi, sur 60 petits problèmes aléatoires d'une journée
(avec ou sans pauses, attente, priorités et urgence) et sur 80 petites
périodes aléatoires de deux ou trois jours (écarts en temps ou en jours,
ordres, jours fermés, disponibilités par jour), que la recherche trouve le
même résultat qu'une énumération de tous les plannings possibles. Chaque
planning rendu est revérifié par `planning.Check`.

**Pourquoi pas de solveur exact.** Jusqu'à la v0.3, la bibliothèque proposait
aussi un modèle exact, résolu par
[go-milp](https://github.com/daniel-sullivan/go-milp) (Go pur). Il prouvait
l'optimum pour quelques candidats, mais ne trouvait aucun planning en
plusieurs minutes sur 60 à 100, même avec le planning glouton comme borne. Il
a été retiré en v0.4.0, avec sa dépendance : les solveurs qui prouvent ces
optimums, comme HiGHS, sont écrits en C ou en C++.

## Développement

```sh
go test ./...               # tests unitaires, exemples et comparaison exhaustive sur de petits problèmes
go test -race -short ./...  # le détecteur de courses, sans les comparaisons exhaustives
golangci-lint run           # linter strict (.golangci.yml), version 2.15 ou plus pour Go 1.27
```

Les tests vérifient les exemples et les fichiers écrits par la commande face
aux schémas JSON, et que les schémas connaissent les mêmes clés et objectifs
que le code. Trois cibles de fuzzing (`config/fuzz_test.go`) donnent aux
lecteurs des fichiers tordus au hasard, à partir des exemples : un fichier
problème, suivi jusqu'au planning et au fichier du reste, qui doit se
relire ; un fichier de planning (`-start`) ; chaque sorte de valeur seule.
`go test` rejoue les cas gardés dans `config/testdata/fuzz` ; pour en
chercher de nouveaux, une cible à la fois :

```sh
go test ./config -run '^$' -fuzz '^FuzzProblemFile$' -fuzztime 10m   # ou FuzzPlanFile, FuzzTable, FuzzValues
```

La commande est compilée avec une optimisation guidée par profil : `go
build` et `go install` prennent d'eux-mêmes
`cmd/igiveyouarendezvous/default.pgo`, un profil processeur de la recherche
sur les exemples, et les mêmes coups prennent de quelques pour cent à une
dizaine de pour cent de temps en moins ; les plannings sont les mêmes. Après
un changement de la recherche, réécrire le profil et comparer avec `go build
-pgo=off` :

```sh
go run scripts/pgo.go . cmd/igiveyouarendezvous/default.pgo
```

Pour voir où une exécution passe son temps ou sa mémoire, sur un problème à
soi : `-cpuprofile` et `-memprofile` écrivent les profils de l'exécution, de
la lecture du problème à l'écriture du planning, et `go tool pprof` les
montre, dans le navigateur avec un graphe en flammes :

```sh
igiveyouarendezvous -timeout 30s -cpuprofile cpu.prof -memprofile mem.prof problem.yaml
go tool pprof -http=:8080 cpu.prof
go tool pprof -http=:8080 -sample_index=alloc_space mem.prof
```

Pour contribuer, signaler un problème ou une vulnérabilité : le
[guide de contribution](CONTRIBUTING.md), en anglais (on peut écrire en
français), et la [politique de sécurité](SECURITY.md).

La CI GitHub (`.github/workflows/ci.yml`) lance les tests avec la
couverture, de nouveau les tests avec le détecteur de concurrence à côté
(sans les comparaisons exhaustives, `-short`), le linter, `osv-scanner` et
zizmor, qui vérifie les workflows eux-mêmes, à chaque push et pull request,
et l'analyse à nouveau chaque semaine. Les actions de tous les workflows sont
épinglées par le commit de leur version, écrite à côté. Dependabot propose les
mises à jour des modules Go et des actions ; ce qu'il ne voit pas, le Go de
`go.mod`, la version de golangci-lint et les nouvelles versions majeures des
modules (un module d'un autre nom : `go.yaml.in/yaml/v4` après
`go.yaml.in/yaml/v3`), un workflow hebdomadaire
(`.github/workflows/versions.yml`) le surveille : il ouvre une issue quand une
version plus récente sort, et la ferme une fois tout monté. Chaque
dimanche soir, un passage profond (`.github/workflows/deep.yml`,
`scripts/deep.sh`) rejoue les comparaisons avec une recherche exhaustive et
les marches sur des problèmes aléatoires sur des milliers de problèmes,
nouveaux chaque semaine, cherche une centaine de gros problèmes, jusqu'à
deux cents candidats, et dix de mille candidats et plus, où aucun meilleur
planning n'est connu mais où chaque règle doit tenir, et ouvre une issue qui
nomme la graine de celui qui échoue : `DEEP_FROM=<graine> DEEP_SEEDS=1 go test -run <test> ./planning/`
le rejoue. Il tourne en huit parties côte à côte, chacune sur sa machine
avec un huitième des problèmes, et un dernier job fait le rapport de toutes ;
une recherche exhaustive qui prend plus de cinq minutes sur un problème est
abandonnée, et le problème compté dans le rapport à côté des meilleurs
plannings que la recherche a manqués : ni l'un ni l'autre ne fait échouer
le passage. Un tag de version (`git tag
v0.1.0 && git push origin v0.1.0`) publie une version avec les zips prêts à
l'emploi du tutoriel (`.github/workflows/release.yml`, `scripts/package.sh`),
chacun avec une attestation de sa provenance, depuis la 0.36.0 : `gh
attestation verify igiveyouarendezvous-linux.zip --repo FrederickFrance/igiveyouarendezvous`
vérifie que le zip a été construit par ce workflow, à partir des sources du
dépôt.

Les changements de chaque version sont dans le [journal des
modifications](CHANGELOG.md) (en anglais) : avant de pousser un tag, ajoutez-y
la section de la version ; la page de la version la reprend comme notes
(`scripts/notes.sh`), et son titre vient de l'en-tête, avec le nom de la
version après la date : `## [0.4.1] - 2026-11-08 "Cinderella" 👠` donne
`v0.4.1 Cinderella 👠` (`scripts/title.sh`).

La [démo en ligne](https://frederickfrance.github.io/igiveyouarendezvous/) est le programme compilé en WebAssembly
(`cmd/igiveyouarendezvous/main_js.go`) derrière une page statique (`web/`),
qui le fait tourner dans un worker : les fichiers qu'il lit et écrit restent
en mémoire (`demo.go`). Le tableau du planning, par recruteur ou par
candidat, est d'abord des données (`web/board.js`), vérifiées avec Node.js
(`cmd/igiveyouarendezvous/testdata/board_test.js`, lancé par les tests Go
quand `node` est là). `scripts/web.sh` la construit dans `dist/web`
(`python3 -m http.server -d dist/web` pour l'essayer), la CI lance les tests
compilés en WebAssembly avec Node.js, et `.github/workflows/pages.yml` la
publie sur GitHub Pages à chaque changement de `main`. Il faut une fois
régler Pages sur « GitHub Actions », dans Settings > Pages.

## Dépendances

| Module | Licence | Utilisé par |
|---|---|---|
| go.yaml.in/yaml/v4 | MIT et Apache-2.0 | `config` |
| github.com/stretchr/testify | MIT | tests seulement |
| github.com/santhosh-tekuri/jsonschema/v6 | Apache-2.0 | tests seulement (les schémas) |

Un binaire distribué doit être accompagné de leurs mentions de copyright et
de licence (et du `NOTICE` de go.yaml.in/yaml).

## Écrire le fichier avec un modèle sur sa propre machine

Rien n'a besoin de sortir de votre ordinateur. Le programme lit le JSON
aussi bien que le YAML — YAML est un sur-ensemble de JSON, donc un fichier
`.json` se charge tel quel — et un modèle qui tourne en local (Ollama,
llama.cpp) peut être contraint à répondre selon un schéma JSON, que le
décodage impose alors : il ne peut pas inventer une clef ni oublier une
durée. Donnez-lui `schema/problem.schema.json` comme schéma et
`prompt/fr.md` comme consignes, puis passez sa réponse directement au
programme.

Ce qu'un schéma ne vérifie pas, c'est le fond : un fichier qui recopie
votre planning au lieu de le modéliser, un lieu écrit de deux façons, une
priorité à l'envers. Lisez `prompt/fr.md` vous-même une fois — c'est court,
et ça nomme les erreurs qu'un modèle commet sur ce format.

## Références

La recherche assemble des méthodes de la littérature, listées ici selon la
norme APA 7 et citées dans la documentation du code là où chacune sert :
accepter un mouvement qui n'est pas pire que le planning d'il y a un certain
nombre de mouvements (Burke & Bykov, 2017), puis, une fois le premier
objectif au mieux possible, un planning pas trop loin du meilleur trouvé
(Dueck, 1993 ; Santini et al., 2018), par un seuil tiré des aggravations
rencontrées (Winker & Fang, 1997) dans l'ordre des objectifs (Geiger, 2012 ;
Bent & Van Hentenryck, 2004, pour le premier objectif, puis le suivant) ;
retirer quelques candidats et les remettre (Schrimpf et al., 2000), choisis
parmi des candidats liés, comme ceux qui partagent un recruteur ou une plage
horaire (Shaw, 1998), ou un morceau du planning d'un candidat qui a beaucoup
d'entretiens, son début, sa fin ou les entretiens autour de celui qui ouvre
ou ferme la journée d'un recruteur (`-cut-from`), comme on retire des suites
de clients d'une tournée (Christiaens & Vanden Berghe, 2020) ; faire entrer
de force un candidat laissé de côté et sortir ceux qui gênent, comme des
clients attendent dans une réserve d'être réinsérés (Lim & Zhang, 2007) ;
les sortes de mouvements choisies d'après ce qu'elles ont récemment apporté
(Ropke & Pisinger, 2006) ; des objectifs dans un ordre strict (Ehrgott,
2005) ; le re-horodatage exact de la journée d'un recruteur (`-exact`), une
programmation dynamique sur les sous-ensembles de ses entretiens (Held &
Karp, 1962) ; deux heures échangées le long d'une chaîne d'entretiens
(`-kempe`), un chemin alterné d'une coloration des arêtes (Gabow & Kariv,
1982), comme à un salon de l'emploi (Bartholdi & McCroan, 1990) ; pour
savoir quand aucun planning ne peut recevoir plus de candidats, un sac à dos
des heures de chaque recruteur (Kellerer et al., 2004), et un prix mis sur les
heures de tous ceux qu'on demande plus qu'ils n'en ont (une relaxation
lagrangienne : Held & Karp, 1970 ; Fisher, 1981) ; et, pour savoir
quand aucun ne répartit mieux le travail, un semi-couplage optimal du
travail que plusieurs recruteurs peuvent faire (Harvey et al., 2006). Cinq
objectifs en viennent aussi : le minimax lexicographique de l'allocation
équitable, sur les rencontres des candidats et des recruteurs, sur le temps
des recruteurs en entretien et sur les regrets des candidats (`fair-share`,
`recruiter-fair-share`, `recruiter-load` et `regret` ; Luss, 1999), et le
problème de la perturbation minimale des emplois du temps (`changes` ;
Müller et al., 2005) ; ce que vaut chaque rappel, un planning par nombre de
rappels, est la remise en état des emplois du temps de Lindahl et al.
(2019) ; recaler dans le même ordre une journée en retard est le décalage à
droite des ateliers (`-late` ; Vieira et al., 2003) ; confier à d'autres les
rendez-vous d'un absent, aux heures annoncées, est la refonte du tableau de
service des infirmières (`-away` ; Moz et Pato, 2003) ; dire pourquoi quelqu'un
n'est pas reçu par le plus petit changement qui suffirait est une explication
contrefactuelle (`-why` ; Korikov et Beck, 2021), après les ensembles de
contraintes qui ne tiennent pas ensemble (Junker, 2004) ; plusieurs plannings
aussi bons et vraiment différents sont la modélisation pour engendrer des
variantes de Brill et al. (1982). Les heures que les gens préfèrent
(`preferred-hours`) sont les heures préférées des emplois du temps (Rudová,
2001) et les fenêtres que demandent des patients (Vieira et al., 2020). Garder quelqu'un de
libre pour remplacer chaque recruteur (`uncovered`) donne une super-solution de la
programmation par contraintes (Hebrard et al., 2004), et c'est la
substituabilité des tableaux de service (Ingels et Maenhout, 2017). Étaler les
entretiens sur les jours (`max-per-day`, `busiest-day`) est ce que les emplois du
temps demandent pour les cours (Bonutti et al., 2012) et pour les examens d'un
étudiant (Carter et al., 1996). Les notes que les candidats donnent aux recruteurs
parmi lesquels ils choisissent, et le regret, sont ceux du problème
d'affectation d'entretiens de CSPLib (`preferences` et `regret` ; Simonis,
s.d.), le moindre regret de chacun étant trouvé par la méthode hongroise
(Kuhn, 1955), qui rend aussi d'un coup, au mieux, les entretiens que
quelques recruteurs tiennent par ces choix à leurs candidats : un très grand
voisinage exploré exactement (Ahuja et al., 2002) ; faire se rencontrer le
plus de convives possible, table après table, est le problème des golfeurs
sociables de CSPLib (`encounters` ; Harvey, s.d.) ; et un recruteur plein
est donné à un candidat qui le note mieux le long d'une chaîne de places,
chaque candidat du chemin prenant, à l'un de ses créneaux, une alternative
qu'il note aussi bien ou mieux, jusqu'à un recruteur qui a de la place : une
chaîne d'éjection (Glover, 1996). Les organisations, dont n'importe quel
délégué peut tenir chacune des rencontres, sont les préférences complexes
des salons professionnels (Ernst et al., 2008).

- Ahuja, R. K., Ergun, Ö., Orlin, J. B., & Punnen, A. P. (2002). A survey of
  very large-scale neighborhood search techniques. *Discrete Applied
  Mathematics, 123*(1–3), 75–102.
  https://doi.org/10.1016/S0166-218X(01)00338-9
- Bartholdi, J. J., III, & McCroan, K. L. (1990). Scheduling interviews for a
  job fair. *Operations Research, 38*(6), 951–960.
  https://doi.org/10.1287/opre.38.6.951
- Bent, R., & Van Hentenryck, P. (2004). A two-stage hybrid local search for
  the vehicle routing problem with time windows. *Transportation Science,
  38*(4), 515–530. https://doi.org/10.1287/trsc.1030.0049
- Bonutti, A., De Cesco, F., Di Gaspero, L., & Schaerf, A. (2012). Benchmarking
  curriculum-based course timetabling: Formulations, data formats, instances,
  validation, visualization, and results. *Annals of Operations Research,
  194*(1), 59–70. https://doi.org/10.1007/s10479-010-0707-0
- Brill, E. D., Jr., Chang, S.-Y., & Hopkins, L. D. (1982). Modeling to
  generate alternatives: The HSJ approach and an illustration using a problem
  in land use planning. *Management Science, 28*(3), 221–235.
  https://doi.org/10.1287/mnsc.28.3.221
- Burke, E. K., & Bykov, Y. (2017). The late acceptance hill-climbing
  heuristic. *European Journal of Operational Research, 258*(1), 70–78.
  https://doi.org/10.1016/j.ejor.2016.07.012
- Carter, M. W., Laporte, G., & Lee, S. Y. (1996). Examination timetabling:
  Algorithmic strategies and applications. *Journal of the Operational Research
  Society, 47*(3), 373–383. https://doi.org/10.2307/3010580
- Christiaens, J., & Vanden Berghe, G. (2020). Slack induction by string
  removals for vehicle routing problems. *Transportation Science, 54*(2),
  417–433. https://doi.org/10.1287/trsc.2019.0914
- Dueck, G. (1993). New optimization heuristics: The great deluge algorithm
  and the record-to-record travel. *Journal of Computational Physics,
  104*(1), 86–92. https://doi.org/10.1006/jcph.1993.1010
- Ehrgott, M. (2005). *Multicriteria optimization* (2nd ed.). Springer.
  https://doi.org/10.1007/3-540-27659-9
- Ernst, A., Singh, G., & Weiskircher, R. (2008). Scheduling meetings at trade
  events with complex preferences. In *Proceedings of the Eighteenth
  International Conference on Automated Planning and Scheduling (ICAPS
  2008)* (pp. 76–82). AAAI Press.
- Federgruen, A., & Groenevelt, H. (1986). Optimal flows in networks with
  multiple sources and sinks, with applications to oil and gas lease
  investment programs. *Operations Research, 34*(2), 218–225.
  https://doi.org/10.1287/opre.34.2.218
- Fujishige, S. (1980). Lexicographically optimal base of a polymatroid with
  respect to a weight vector. *Mathematics of Operations Research, 5*(2),
  186–196. https://doi.org/10.1287/moor.5.2.186
- Fisher, M. L. (1981). The Lagrangian relaxation method for solving integer
  programming problems. *Management Science, 27*(1), 1–18.
  https://doi.org/10.1287/mnsc.27.1.1
- Gabow, H. N., & Kariv, O. (1982). Algorithms for edge coloring bipartite
  graphs and multigraphs. *SIAM Journal on Computing, 11*(1), 117–129.
  https://doi.org/10.1137/0211009
- Geiger, M. J. (2012). Applying the threshold accepting metaheuristic to
  curriculum based course timetabling: A contribution to the second
  international timetabling competition ITC 2007. *Annals of Operations
  Research, 194*(1), 189–202. https://doi.org/10.1007/s10479-010-0703-4
- Glover, F. (1996). Ejection chains, reference structures and alternating
  path methods for traveling salesman problems. *Discrete Applied
  Mathematics, 65*(1–3), 223–253.
  https://doi.org/10.1016/0166-218X(94)00037-E
- Harvey, N. J. A., Ladner, R. E., Lovász, L., & Tamir, T. (2006).
  Semi-matchings for bipartite graphs and load balancing. *Journal of
  Algorithms, 59*(1), 53–78. https://doi.org/10.1016/j.jalgor.2005.01.003
- Harvey, W. (n.d.). CSPLib problem 010: Social golfers problem. In
  C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P. Gent (Eds.),
  *CSPLib: A problem library for constraints*.
  http://www.csplib.org/Problems/prob010
- Hebrard, E., Hnich, B., & Walsh, T. (2004). Super solutions in constraint
  programming. In J.-C. Régin & M. Rueher (Eds.), *Integration of AI and OR
  techniques in constraint programming for combinatorial optimization problems*
  (Lecture Notes in Computer Science, Vol. 3011, pp. 157–172). Springer.
  https://doi.org/10.1007/978-3-540-24664-0_11
- Held, M., & Karp, R. M. (1962). A dynamic programming approach to sequencing
  problems. *Journal of the Society for Industrial and Applied Mathematics,
  10*(1), 196–210. https://doi.org/10.1137/0110015
- Held, M., & Karp, R. M. (1970). The traveling-salesman problem and minimum
  spanning trees. *Operations Research, 18*(6), 1138–1162.
  https://doi.org/10.1287/opre.18.6.1138
- Ingels, J., & Maenhout, B. (2017). Employee substitutability as a tool to
  improve the robustness in personnel scheduling. *OR Spectrum, 39*(3),
  623–658. https://doi.org/10.1007/s00291-017-0476-0
- Junker, U. (2004). QuickXplain: Preferred explanations and relaxations for
  over-constrained problems. In *Proceedings of the Nineteenth National
  Conference on Artificial Intelligence* (pp. 167–172). AAAI Press.
- Kellerer, H., Pferschy, U., & Pisinger, D. (2004). *Knapsack problems*.
  Springer. https://doi.org/10.1007/978-3-540-24777-7
- Korikov, A., & Beck, J. C. (2021). Counterfactual explanations via inverse
  constraint programming. In L. D. Michel (Ed.), *27th International
  Conference on Principles and Practice of Constraint Programming (CP 2021)*
  (LIPIcs, Vol. 210, 35:1–35:16). Schloss Dagstuhl.
  https://doi.org/10.4230/LIPIcs.CP.2021.35
- Kuhn, H. W. (1955). The Hungarian method for the assignment problem.
  *Naval Research Logistics Quarterly, 2*(1–2), 83–97.
  https://doi.org/10.1002/nav.3800020109
- Lim, A., & Zhang, X. (2007). A two-stage heuristic with ejection pools
  and generalized ejection chains for the vehicle routing problem with time
  windows. *INFORMS Journal on Computing, 19*(3), 443–457.
  https://doi.org/10.1287/ijoc.1060.0186
- Lindahl, M., Stidsen, T., & Sørensen, M. (2019). Quality recovering of
  university timetables. *European Journal of Operational Research, 276*(2),
  422–435. https://doi.org/10.1016/j.ejor.2019.01.026
- Luss, H. (1999). On equitable resource allocation problems: A
  lexicographic minimax approach. *Operations Research, 47*(3), 361–378.
  https://doi.org/10.1287/opre.47.3.361
- Megiddo, N. (1974). Optimal flows in networks with multiple sources and
  sinks. *Mathematical Programming, 7*, 97–107.
  https://doi.org/10.1007/BF01585506
- Moz, M., & Pato, M. V. (2003). An integer multicommodity flow model applied
  to the rerostering of nurse schedules. *Annals of Operations Research,
  119*(1), 285–301. https://doi.org/10.1023/A:1022907212477
- Müller, T., Rudová, H., & Barták, R. (2005). Minimal perturbation problem
  in course timetabling. In E. K. Burke & M. A. Trick (Eds.), *Practice and
  theory of automated timetabling V* (Lecture Notes in Computer Science,
  Vol. 3616, pp. 126–146). Springer. https://doi.org/10.1007/11593577_8
- Ropke, S., & Pisinger, D. (2006). An adaptive large neighborhood search
  heuristic for the pickup and delivery problem with time windows.
  *Transportation Science, 40*(4), 455–472.
  https://doi.org/10.1287/trsc.1050.0135
- Rudová, H. (2001). *Soft scheduling*. arXiv.
  https://doi.org/10.48550/arXiv.cs/0106004
- Santini, A., Ropke, S., & Hvattum, L. M. (2018). A comparison of
  acceptance criteria for the adaptive large neighbourhood search
  metaheuristic. *Journal of Heuristics, 24*(5), 783–815.
  https://doi.org/10.1007/s10732-018-9377-x
- Schrimpf, G., Schneider, J., Stamm-Wilbrandt, H., & Dueck, G. (2000). Record
  breaking optimization results using the ruin and recreate principle.
  *Journal of Computational Physics, 159*(2), 139–171.
  https://doi.org/10.1006/jcph.1999.6413
- Shaw, P. (1998). Using constraint programming and local search methods to
  solve vehicle routing problems. In M. Maher & J.-F. Puget (Eds.),
  *Principles and practice of constraint programming — CP98* (Lecture Notes in
  Computer Science, Vol. 1520, pp. 417–431). Springer.
  https://doi.org/10.1007/3-540-49481-2_30
- Simonis, H. (n.d.). CSPLib problem 062: Interview assignment problem. In
  C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P. Gent (Eds.), *CSPLib:
  A problem library for constraints*. http://www.csplib.org/Problems/prob062
- Vieira, B., Demirtas, D., van de Kamer, J. B., Hans, E. W., Rousseau, L.-M.,
  Lahrichi, N., & van Harten, W. H. (2020). Radiotherapy treatment scheduling
  considering time window preferences. *Health Care Management Science*,
  *23*(4), 520–534. https://doi.org/10.1007/s10729-020-09510-8
- Vieira, G. E., Herrmann, J. W., & Lin, E. (2003). Rescheduling
  manufacturing systems: A framework of strategies, policies, and methods.
  *Journal of Scheduling, 6*(1), 39–62.
  https://doi.org/10.1023/A:1022235519958
- Winker, P., & Fang, K.-T. (1997). Application of threshold-accepting to
  the evaluation of the discrepancy of a set of points. *SIAM Journal on
  Numerical Analysis, 34*(5), 2028–2042.
  https://doi.org/10.1137/S0036142995286076

## Licence

Au choix, [0BSD](LICENSE) ou [WTFPL](WTFPL.txt), version 2 : faites-en ce que
vous voulez, sans condition. Les deux disent la même chose ; la 0BSD est celle
que pkg.go.dev reconnaît, pour qu'il affiche la documentation.

Ce programme est fourni sans aucune garantie, dans la mesure permise par la
loi.
