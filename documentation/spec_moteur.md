# Spec — Machine à états du moteur Skull

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Périmètre :** la machine à états du jeu uniquement. Pas de réseau, pas de protocole, pas de lobby, pas d'UI. Ces sujets sont couverts par [spec_protocole.md](spec_protocole.md) et les specs dédiées.
> **Référence règles :** [regles_skull.md](regles_skull.md)
> **Référence protocole :** [spec_protocole.md](spec_protocole.md)
> **Référence session :** [spec_session.md](spec_session.md)

---

## 1. Principes directeurs

### 1.1 Le moteur est une machine à états pure

- Le moteur reçoit des **actions** (intentions de joueurs) et produit des **événements** (faits constatés).
- Il ne connaît ni le réseau, ni les connexions, ni le temps réel. Les timeouts sont une préoccupation du serveur, pas du moteur.
- À tout instant, la machine expose :
  - l'état courant (phase + sous-état),
  - la liste des **joueurs attendus** (ceux dont on attend une action),
  - la liste des **actions légales** pour chacun.

### 1.2 Un joueur attendu n'est pas toujours « le joueur dont c'est le tour »

Le jeu de société physique contient plusieurs situations où l'acteur n'est pas le joueur courant :

| Situation | Acteur |
|---|---|
| Pose du premier disque (phase 1) | **tous** les joueurs, simultanément |
| Pose ou défi (phase 2) | le joueur courant, séquentiel |
| Enchères (phase 3) | le joueur courant des enchères, séquentiel |
| Révélation (phase 4) | le Challenger uniquement |
| Crâne adverse retourné | **le propriétaire du crâne** (choisit le disque à défausser) |
| Crâne propre retourné | le Challenger (choisit lui-même) |
| Challenger éliminé sur son propre crâne | le Challenger éliminé (désigne le prochain premier joueur) |
| Sursis *Dernière chance* | le joueur sur le point d'être éliminé |

Conséquence de conception : le moteur ne doit pas modéliser « un tour » mais **un ensemble de joueurs attendus** (0, 1 ou plusieurs) à chaque état.

### 1.3 Règles maison : points d'extension dès la conception

Les règles maison ne sont pas encore définies, mais elles le seront. La machine doit donc être pilotée par une **configuration de règles** (`RulesConfig`) figée au démarrage de la partie et consultée à chaque point de décision. Tout comportement paramétrable identifié est marqué **[EXT]** dans cette spec.

Principes :
- Une règle maison ne doit jamais nécessiter de modifier la structure des états — seulement des gardes, des paramètres ou des sous-flux optionnels.
- Les variantes sont des **flags combinables**, pas des modes exclusifs.
- Toute règle officielle incertaine ou trou dans les règles (voir §8) est un candidat naturel à un flag.

Configuration initiale connue :

| Clé | Défaut officiel | Rôle |
|---|---|---|
| `last_chance_disc` | false | Variante officielle *Dernière chance* |
| `double_elimination_first_player` | `"next_after_challenger"` (défaut, seule valeur v1, cf. §8.3) | Qui devient premier joueur si Challenger et propriétaire du crâne sont éliminés simultanément |

**Règles fixes en v1 (non configurables, retirées de `RulesConfig`) :** `challenges_to_win = 2` (1 défi gagné = `mat_flipped`, 2 défis gagnés = victoire ; la règle maison `> 2` est retirée) ; `lone_skull_elimination = true` (élimination par crâne solitaire toujours active, cf. §5.4 et [spec_protocole.md](spec_protocole.md) §6.4).

### 1.4 Information cachée

- La machine connaît tout (état omniscient).
- La production de **vues filtrées par joueur** est une fonction séparée, hors périmètre de cette spec, mais la machine doit émettre des événements suffisamment précis pour permettre ce filtrage (ex. : l'événement « disque perdu » ne doit pas révéler la nature du disque dans sa partie publique). Mise en œuvre : [spec_protocole.md](spec_protocole.md) §7.6 et §8.2.

---

## 2. Entités

```
Game
├── config : RulesConfig
├── players : Player[3..6]           (ordre circulaire fixe = ordre de table)
├── first_player : PlayerId
├── round_number : int
├── state : StateMachineState
└── winner : PlayerId | nil

Player
├── id
├── hand : Disc[]                    (privé — visible du seul propriétaire)
├── stack : Disc[]                   (pile ordonnée ; sommet = dernier posé)
│                                    (nature et ordre secrets ; seul len(stack) est public)
├── mat_flipped : bool               (true = 1 défi déjà remporté — public)
├── challenges_won : int             (nombre de défis remportés, 0..2 ;
│                                     cohérent avec mat_flipped)
├── has_last_chance : bool           (variante)
└── eliminated : bool                (public)

Disc : Flower | Skull | LastChance   (LastChance = variante, compte comme Flower)
```

**Invariant élimination :** un joueur est éliminé si et seulement si `len(hand) + len(stack) == 0` **ou** si la règle du crâne solitaire s'applique (§5.4). Un joueur éliminé ne reçoit plus jamais la main, ne pose plus, n'enchérit plus ; ses disques sont retirés du jeu.

**Invariant participation :** chaque joueur non éliminé commence chaque manche avec au moins 1 disque (sinon il aurait déjà été éliminé).

---

## 3. Vue d'ensemble — les états

```mermaid
stateDiagram-v2
    [*] --> GAME_SETUP
    GAME_SETUP --> ROUND_PREP : démarrage partie
    ROUND_PREP --> PLACE_OR_CHALLENGE : tous les joueurs ont posé
    PLACE_OR_CHALLENGE --> PLACE_OR_CHALLENGE : joueur pose, joueur suivant
    PLACE_OR_CHALLENGE --> BIDDING : défi lancé
    BIDDING --> BIDDING : enchère / passe
    BIDDING --> REVEAL_OWN : fin des enchères
    REVEAL_OWN --> REVEAL_OTHERS : pile propre épuisée (fleurs)
    REVEAL_OWN --> ROUND_END : pari atteint (réussite)
    REVEAL_OWN --> PENALTY : crâne retourné
    REVEAL_OTHERS --> REVEAL_OTHERS : fleur, continuer
    REVEAL_OTHERS --> ROUND_END : pari atteint (réussite)
    REVEAL_OTHERS --> PENALTY : crâne retourné
    PENALTY --> LAST_CHANCE_OFFER : dernier disque perdu, variante active, disque dispo
    PENALTY --> DESIGNATE_FIRST_PLAYER : challenger éliminé sur son propre crâne
    PENALTY --> ROUND_END : sinon
    LAST_CHANCE_OFFER --> ROUND_END
    LAST_CHANCE_OFFER --> DESIGNATE_FIRST_PLAYER : refus + éliminé sur propre crâne
    DESIGNATE_FIRST_PLAYER --> ROUND_END
    ROUND_END --> GAME_END : victoire (2 défis / dernier survivant)
    ROUND_END --> ROUND_PREP : manche suivante
    GAME_END --> [*]
```

---

## 4. Détail des états

### 4.1 `GAME_SETUP`

- **Entrée :** création de la partie.
- **Rôle :** distribution des sets, tapis face vierge, choix du premier joueur.
- **Acteurs attendus :** aucun dans le moteur — la composition de la partie (qui joue, ordre de table, pseudo) est fixée **avant** l'entrée dans le moteur, par le lobby. Le premier joueur initial est soit fourni, soit tiré au hasard (la règle officielle « a offert des fleurs récemment » est hors scope digital).
- **[EXT]** le mode de sélection du premier joueur initial est paramétrable.
- **Transition :** → `ROUND_PREP` (round_number = 1).

### 4.2 `ROUND_PREP` — pose simultanée du premier disque

- **Acteurs attendus :** **tous les joueurs non éliminés, simultanément**. Chacun doit poser exactement 1 disque de sa main, face cachée, sur son tapis (pile vide à cet instant).
- **Actions légales :**
  - `PlaceInitialDisc(player, disc)` — une seule fois par joueur et par manche. Le disque choisi est retiré de la main et devient le fond de la pile.
- **Particularité :** c'est le seul état **non séquentiel** du jeu. Le moteur mémorise quels joueurs ont posé ; l'état ne se résout que lorsque tous ont posé.
- **Note moteur :** le moteur n'impose aucun timeout. C'est le serveur qui gère l'absence : délai de grâce de 60 s puis forfait automatique, ou message explicite `forfeit` ([spec_session.md](spec_session.md) §3-4).
- **Transition :** → `PLACE_OR_CHALLENGE`, joueur courant = premier joueur de la manche.

### 4.3 `PLACE_OR_CHALLENGE` — pose ou défi

- **Acteur attendu :** exactement 1 joueur (le joueur courant), en tournant dans le sens horaire parmi les joueurs **non éliminés**.
- **Actions légales (exactement une) :**
  - `PlaceDisc(player, disc)` — pose un disque de sa main au sommet de sa pile. **Illégal si la main est vide.**
  - `StartChallenge(player, n)` — avec `1 ≤ n ≤ total_discs_on_mats`. **Toujours légal** (même main vide — c'est d'ailleurs alors l'unique action possible).
- **Invariant anti-deadlock :** la partie ne peut pas se bloquer ici, car `StartChallenge` est toujours disponible. `total_discs_on_mats ≥ nb_joueurs_vivants ≥ 2` à ce stade.
- **Transitions :**
  - `PlaceDisc` → même état, joueur courant = joueur non éliminé suivant.
  - `StartChallenge` → `BIDDING`. La phase de pose cesse **immédiatement** : plus aucun disque ne peut être ajouté cette manche.
- **[EXT]** règle maison possible : imposer un minimum de disques posés avant de pouvoir lancer un défi (ex. « chacun doit avoir posé au moins 2 disques »).

### 4.4 `BIDDING` — enchères

- **Contexte :** `current_bid` (montant du défi initial), `current_bidder` (le lanceur), `passed` (ensemble des joueurs sortis des enchères).
- **Acteur attendu :** exactement 1 joueur — en partant de la **gauche du lanceur** (sens horaire), en sautant les joueurs éliminés et ceux ayant passé.
- **Actions légales :**
  - `Bid(player, k)` avec `current_bid < k ≤ total_discs_on_mats`.
  - `Pass(player)` — définitif pour la manche.
- **Fin des enchères (court-circuit ou extinction) :**
  1. Si un joueur annonce `k == total_discs_on_mats` → fin **immédiate**, ce joueur devient Challenger (personne ne peut surenchérir).
  2. Si tous les autres joueurs non éliminés ont passé → `current_bidder` devient Challenger.
- **Invariant :** il y a **toujours** un Challenger — au minimum le lanceur initial, qui ne peut pas « passer » sur son propre défi. (Le lanceur n'est jamais interrogé à nouveau sauf si d'autres surenchérissent ; s'il est interrogé et passe, c'est qu'il y a une enchère plus haute détenue par quelqu'un d'autre.)
- **Transition :** → `REVEAL_OWN` avec `target = current_bid`, `revealed_count = 0`.
- **[EXT]** règle maison possible : enchères limitées à un tour de table.

### 4.5 `REVEAL_OWN` — révélation de la pile du Challenger

- **Acteur attendu :** le Challenger uniquement.
- **Actions légales :**
  - `RevealNextOwnDisc()` — retourne le disque au sommet de sa propre pile. **Obligatoire : aucune autre action possible** tant que la pile propre n'est pas épuisée et le pari non atteint.
- **Résolution à chaque révélation :**
  - `revealed_count += 1`.
  - Si le disque est un **crâne** → arrêt immédiat, → `PENALTY` avec `skull_owner = challenger`.
  - Si `revealed_count == target` → défi réussi, → `ROUND_END` (succès). Cela peut arriver **avant** d'avoir épuisé sa pile (cas `target < len(stack)`).
  - Si la pile propre est épuisée (toutes fleurs) et `revealed_count < target` → → `REVEAL_OTHERS`.
- **Note :** le crâne retourné est public — tous voient qu'un crâne a été retourné et chez qui. Ce qui reste secret : tout le reste.

### 4.6 `REVEAL_OTHERS` — révélation chez les adversaires

- **Acteur attendu :** le Challenger uniquement.
- **Actions légales :**
  - `RevealOpponentDisc(target_player)` — retourne le disque au sommet de la pile du joueur adverse choisi. Légal uniquement si ce joueur a encore des disques empilés. **Choix libre** : il n'est pas obligé de vider un tapis avant d'en changer.
- **Résolution identique :**
  - Fleur : `revealed_count += 1` ; si `== target` → → `ROUND_END` (succès).
  - Crâne → arrêt immédiat, → `PENALTY` avec `skull_owner = target_player`.
- **Invariant numérique :** l'épuisement total des disques avant d'atteindre `target` est **impossible** (le pari est borné par le total des disques, aucun disque ne quitte la table pendant la révélation). Le moteur doit néanmoins contenir une assertion défensive.

### 4.7 `PENALTY` — défausse d'un disque du Challenger

État à sous-flux selon le propriétaire du crâne :

#### 4.7a. Crâne adverse (`skull_owner ≠ challenger`)

1. Les disques du Challenger — sa main **et** sa pile — sont rassemblés et mélangés (le mélange est un fait moteur, pas une action).
2. **Acteur attendu : le propriétaire du crâne.**
   - Action : `PickDiscToDiscard(index)` — choix aveugle d'une position parmi les disques étalés du Challenger.
   - **Note de conception :** comme le choix est fait sans aucune information, un tirage aléatoire côté moteur serait mathématiquement équivalent. Le choix manuel est conservé pour le « rituel » et l'expérience joueur. **[EXT]** flag `auto_random_discard` possible.
   - Si le propriétaire du crâne vient d'être éliminé par la règle du crâne solitaire (§5.4), il reste l'acteur attendu de cette dernière action ; en cas d'absence, le serveur applique `PickDiscToDiscard(0)` ([spec_session.md](spec_session.md) §3.2).
3. Le disque choisi est **retiré définitivement** du jeu. Sa nature est révélée **au Challenger uniquement** (l'événement public dit « le Challenger perd 1 disque », l'événement privé dit lequel).
4. Le Challenger récupère ses disques restants en main. Sa pile est vide.

#### 4.7b. Crâne propre (`skull_owner == challenger`)

1. Le Challenger rassemble pareillement tous ses disques.
2. **Acteur attendu : le Challenger.**
   - Action : `ChooseDiscToDiscard(disc)` — il choisit en connaissance de cause (il voit sa main ; les disques de la pile redeviennent consultables à ce moment-là puisqu'il les reprend en main).
3. Même retrait définitif, même secret vis-à-vis des autres.

#### 4.7c. Vérification d'élimination (dans les deux cas)

Après la défausse :

- **Si le Challenger a encore ≥ 1 disque** → détermination du premier joueur :
  - premier joueur suivant = le **Challenger** → `ROUND_END` (échec).
- **Si le Challenger n'a plus aucun disque** → il devrait être éliminé :
  - Si variante *Dernière chance* active **et** disque encore disponible → `LAST_CHANCE_OFFER`.
  - Sinon → élimination effective, puis :
    - crâne adverse → premier joueur suivant = **propriétaire du crâne** → `ROUND_END` ;
    - crâne propre → → `DESIGNATE_FIRST_PLAYER`.
  - **Attention (cf. §5.4) :** si le crâne retourné était le **crâne solitaire** d'un adversaire, cet adversaire est lui aussi éliminé — indépendamment de la défausse. Voir le trou de règle §8.3 si les deux éliminations coïncident.

#### 4.7d. Cas limite : pile ou main vide au moment de la défausse ?

Impossible : pour retourner un crâne, il faut des disques en jeu, et le Challenger en a toujours au moins un au total avant la défausse. Assertion défensive.

### 4.8 `LAST_CHANCE_OFFER` — variante [EXT]

- **Condition d'entrée :** Challenger à zéro disque après défausse, `last_chance_disc == true` dans la config, disque encore disponible (jamais utilisé cette partie).
- **Acteur attendu :** le Challenger (menacé d'élimination).
- **Actions légales :**
  - `TakeLastChance()` → il repart avec exactement 1 disque *Dernière chance* en main (compte comme une Fleur à tous égards). Le disque est marqué `in_use` et ne pourra plus jamais être repris par personne d'autre.
  - `RefuseLastChance()` → élimination normale (le disque reste disponible au centre !).
- **Si le détenteur perd ce disque** lors d'une future pénalité : le disque est retiré du jeu (`consumed`) ; si c'était son dernier disque, il est éliminé, sinon il continue avec ses autres disques.
- **Précisions (tranchées v1) :**
  - le refus est autorisé : `RefuseLastChance()` est une action légale, le disque reste disponible au centre ;
  - le disque *Dernière chance* posé sur le tapis et jamais retourné en fin de manche revient en main normalement (c'est une Fleur comme les autres).

### 4.9 `DESIGNATE_FIRST_PLAYER`

- **Condition d'entrée :** Challenger éliminé en retournant son **propre** crâne.
- **Acteur attendu :** le Challenger éliminé (dernière action avant de quitter la partie).
- **Action légale :** `DesignateFirstPlayer(player)` — parmi les joueurs non éliminés.
- **Transition :** → `ROUND_END`.

### 4.10 `ROUND_END` — fin de manche

État transitoire (aucun acteur attendu, résolution immédiate par le moteur) :

1. **Récupération :** chaque joueur non éliminé reprend tous ses disques en main. **Aucun disque non retourné n'est révélé** — le moteur ne doit pas émettre d'événement dévoilant leur nature.
2. **Vérification crâne solitaire (§5.4)** si pas déjà traitée.
3. **Vérifications de victoire, dans l'ordre :**
   - si succès et `challenges_won(challenger) == 2` → `GAME_END`, winner = Challenger, raison `challenges_won` ;
   - si un seul joueur non éliminé reste → `GAME_END`, winner = ce joueur, raison `last_survivor` ;
   - si aucun joueur non éliminé ne reste (double élimination simultanée sur les deux derniers joueurs) → `GAME_END`, winner = `null`, raison `draw`.
4. **Sinon :** fixation du premier joueur suivant selon la table §5.1, `round_number += 1`, → `ROUND_PREP`.

### 4.11 `GAME_END`

- État terminal. `winner` renseigné, sauf en cas de `draw` (égalité par élimination simultanée de tous les survivants). Le moteur n'accepte plus aucune action.

### 4.12 `Forfeit` — élimination par forfait (action transverse)

Action hors flux normal, disponible dans tout état non terminal (`ROUND_PREP` à `DESIGNATE_FIRST_PLAYER`) pour tout joueur **non éliminé**. Elle est déclenchée par le serveur à la suite du message `forfeit` ou de l'expiration du délai de grâce ([spec_session.md](spec_session.md) §4).

1. **Élimination immédiate :** le joueur est marqué `eliminated` ; sa main, sa pile et, le cas échéant, le **tas rassemblé en `PENALTY`** sont retirés du jeu ; ses disques déjà retournés dans la tentative en cours sont retirés de `revealed`. Événement `PlayerEliminated { player, reason: "forfeit" }`.
2. **Vérification de survie :** s'il ne reste qu'un joueur non éliminé → `GAME_END`, winner = ce joueur, raison `last_survivor` ; la manche est close sans résultat de défi (`RoundEnded.result = "aborted"`). Un Challenger en `LAST_CHANCE_OFFER` compte comme non éliminé, même s'il n'a momentanément aucun disque ; s'il devient le dernier survivant, la partie se termine sans résoudre l'offre.
3. **Mise à jour des références :** le joueur est retiré de `expected_actors`, `passed` et des éligibles aux enchères ; s'il était `first_player`, le premier joueur devient le suivant non éliminé dans le sens horaire.
4. **Manche bloquante :** la manche en cours s'arrête **sans résultat de défi** (`RoundEnded { result: "aborted" }`) si :
   - le joueur était le **Challenger** (`current_bidder` en `BIDDING`, ou en `REVEAL_OWN`, `REVEAL_OTHERS`, `PENALTY`, `LAST_CHANCE_OFFER`) ;
   - le joueur était le **chooser** en `PENALTY` (propriétaire du crâne ou Challenger) ;
   - le joueur détenait la **plus haute enchère** (`current_bidder`) en `BIDDING` ;
   - après retrait de ses disques, le pari devient **impossible** (`target > total_discs_on_mats`, ou plus aucun adversaire n'a de disque caché en `REVEAL_OTHERS`).

   Dans ce cas : `RoundEnded { result: "aborted", next_first_player }`, puis `GAME_END` s'il ne reste qu'un survivant, sinon `ROUND_PREP` (manche suivante). `next_first_player` est le `first_player` courant s'il n'est pas éliminé, sinon le suivant non éliminé dans le sens horaire.
5. **Sinon la manche continue :** l'état courant est mis à jour avec les acteurs restants :
   - `ROUND_PREP` : le joueur est retiré des acteurs attendus ; si plus aucun acteur attendu, → `PLACE_OR_CHALLENGE` ;
   - `PLACE_OR_CHALLENGE` : s'il était le joueur courant, le joueur courant devient le suivant non éliminé ; sinon inchangé ;
   - `BIDDING` : s'il n'était pas `current_bidder`, il est retiré des éligibles/`passed` ; si l'acteur attendu était lui, on passe au suivant non éliminé n'ayant pas passé ; si plus aucun autre joueur non éliminé n'est éligible, les enchères se terminent (`current_bidder` devient Challenger → `REVEAL_OWN`) ;
   - `REVEAL_OWN` / `REVEAL_OTHERS` : le Challenger continue ; si plus aucune cible valide ou si `target` est devenu impossible, la manche s'arrête (cas 4) ;
   - `PENALTY` : si le joueur n'était ni Challenger ni chooser, la pénalité continue ; s'il était chooser, cas 4 ;
   - `LAST_CHANCE_OFFER` : si le joueur n'était pas le Challenger, l'offre continue ;
   - `DESIGNATE_FIRST_PLAYER` : si le joueur n'était pas l'acteur attendu, la désignation continue avec la liste des non-éliminés mise à jour.

> **Acteur attendu déjà éliminé :** un joueur éliminé ne peut pas exécuter `Forfeit` (déjà éliminé). S'il est absent alors qu'il est acteur attendu (`DESIGNATE_FIRST_PLAYER`, ou chooser éliminé en `PENALTY`), le serveur applique l'action par défaut définie dans [spec_session.md](spec_session.md) §3.2.

---

## 5. Règles transverses et tables de décision

### 5.1 Table du premier joueur suivant

| Issue de la manche | Premier joueur suivant |
|---|---|
| Défi réussi, partie continue | le Challenger |
| Défi raté, Challenger non éliminé | le Challenger |
| Défi raté sur crâne adverse, Challenger éliminé | le propriétaire du crâne |
| Défi raté sur crâne propre, Challenger éliminé | joueur désigné par le Challenger éliminé (`DESIGNATE_FIRST_PLAYER`) |
| Challenger **et** propriétaire du crâne éliminés simultanément | **`next_after_challenger`** (seule valeur v1) : prochain non éliminé dans le sens horaire après le Challenger — cf. §8.3 |

### 5.2 Incrémentation des défis réussis

- Un défi réussi incrémente `challenges_won` (0 → 1 → 2) et bascule `mat_flipped` à `true` s'il ne l'était pas.
- **Victoire immédiate** dès que `challenges_won == 2` (le 2e défi réussi, ou un succès alors que `mat_flipped` est déjà `true`) : `GAME_END`, winner = Challenger.
- En v1, `challenges_to_win` n'est pas configurable : il vaut toujours **2**. Un défi gagné = tapis retourné (`mat_flipped`), deux défis gagnés = victoire et fin de partie. La règle maison `challenges_to_win > 2` est retirée.

### 5.3 Total des disques « sur la table »

`total_discs_on_mats = Σ len(stack)` pour tous les joueurs **non éliminés**. Les disques en main ne comptent pas. Ce total est public et borne les enchères. Il reste constant pendant les enchères et la tentative, **sauf** retrait de disques par un forfait ou une élimination (§4.12, §5.4) — ce qui peut rendre le pari impossible et arrêter la manche. Il diminue ensuite lors de la pénalité (rassemblement puis défausse), sans remettre en cause le pari déjà résolu.

### 5.4 Règle du crâne solitaire

- Un joueur dont le **seul disque restant** (main + pile confondues) est un crâne **n'est pas éliminé** tant que ce crâne n'est pas retourné.
- Si ce crâne est posé puis **retourné par quiconque** (adversaire ou lui-même) → élimination immédiate de ce joueur, même si ce n'est pas lui qui subit la pénalité.
- **Point de vigilance moteur :** cette élimination s'applique au **propriétaire** du crâne, qui n'est pas le Challenger dans le cas général. Le cas « Challenger et propriétaire éliminés le même tour » est possible (§8.3).
- En v1, cette règle est **toujours active** : `lone_skull_elimination=false` est retiré de `RulesConfig` ([spec_protocole.md](spec_protocole.md) §6.4), ce qui garantit la terminaison des parties sans plafond de manches (cf. §8.4).

### 5.5 Ce qui est public vs privé

Table de référence pour le filtrage des vues ; mise en œuvre dans [spec_protocole.md](spec_protocole.md) §7.6.

| Information | Visibilité |
|---|---|
| Nombre de disques sur chaque tapis | public (`players[].stack_count`) |
| Nombre de disques en main de chaque joueur | public (`players[].hand_count`) — décision §8.5 |
| Nature/ordre des piles | secret total, même pour le propriétaire |
| Main d'un joueur | privée à ce joueur (`self.hand`) |
| Crâne retourné pendant une révélation | public |
| Nature du disque défaussé en pénalité | privée au Challenger uniquement, même si c'est l'adversaire qui a choisi — décision §8.2, implémenté par `DiscDiscarded.disc` ([spec_protocole.md](spec_protocole.md) §8.2) |
| `mat_flipped`, éliminations, enchères | public |

---

## 6. Catalogue des actions (interface du moteur)

| Action | État(s) où légale | Acteur |
|---|---|---|
| `PlaceInitialDisc(disc)` | `ROUND_PREP` | chaque joueur non éliminé, une fois |
| `PlaceDisc(disc)` | `PLACE_OR_CHALLENGE` | joueur courant (main non vide) |
| `StartChallenge(n)` | `PLACE_OR_CHALLENGE` | joueur courant |
| `Bid(k)` | `BIDDING` | joueur d'enchère courant |
| `Pass()` | `BIDDING` | joueur d'enchère courant |
| `RevealNextOwnDisc()` | `REVEAL_OWN` | Challenger |
| `RevealOpponentDisc(target)` | `REVEAL_OTHERS` | Challenger |
| `PickDiscToDiscard(index)` | `PENALTY` (crâne adverse) | propriétaire du crâne |
| `ChooseDiscToDiscard(disc)` | `PENALTY` (crâne propre) | Challenger |
| `TakeLastChance()` / `RefuseLastChance()` | `LAST_CHANCE_OFFER` | Challenger éliminé |
| `DesignateFirstPlayer(player)` | `DESIGNATE_FIRST_PLAYER` | Challenger éliminé |
| `Forfeit()` | tout état non terminal | tout joueur non éliminé (action transverse, cf. §4.12) |

Toute action reçue dans un état où elle est illégale, ou par un acteur non attendu, est **rejetée sans effet** (erreur explicite, pas de mutation).

---

## 7. Invariants que le moteur doit garantir (base de la suite de tests, cf. [spec_tests.md](spec_tests.md) §5)

1. Un joueur éliminé ne peut plus jamais être acteur ni cible d'enchère, sauf comme acteur attendu d'une dernière action de résolution (`DESIGNATE_FIRST_PLAYER`, ou chooser en `PENALTY` s'il vient d'être éliminé par crâne solitaire).
2. Le total `len(hand) + len(stack)` d'un joueur ne diminue que par une défausse de pénalité, une élimination par crâne solitaire ou un forfait — jamais autrement.
3. Il existe toujours exactement un Challenger à la fin des enchères.
4. `target` ne dépasse jamais le total des disques sur la table.
5. Pendant `REVEAL_*`, l'ordre de révélation de la pile propre est strictement sommet→base, sans saut.
6. La pose de disques est impossible après le premier `StartChallenge` de la manche.
7. Un joueur ayant passé ne peut plus enchérir de la manche.
8. En fin de manche, tous les disques non perdus reviennent dans les mains de leurs propriétaires.
9. La partie se termine toujours : par victoire de défi, ou par éliminations — cf. §8.4 pour le cas pathologique.
10. Les événements publics ne révèlent jamais la nature d'un disque caché.
11. Un forfait élimine immédiatement le joueur sans jamais laisser une manche bloquée : soit la manche continue de façon jouable, soit elle est close sans résultat (`RoundEnded.result = "aborted"`).

---

## 8. Trous de règles et questions ouvertes

*(Les règles officielles ne couvrent pas tout ; ces points doivent être tranchés — potentiellement en règles maison paramétrables.)*

### 8.1 Le Challenger peut-il lancer un défi alors qu'il n'a rien posé en phase 2 ?
Oui — le défi minimum est 1 et ne dépend pas de sa propre pile. Pas de trou, mais à couvrir en test (bluff total).

### 8.2 Qui sait quel disque a été défaussé quand l'adversaire choisit ?
Lecture officielle : « retiré définitivement du jeu sans être montré à quiconque (**seul le Challenger sait** s'il a perdu une Fleur ou son Crâne) ». Donc même le propriétaire du crâne — qui a pourtant physiquement choisi le disque — ne le voit pas. À implémenter ainsi, mais interaction subtile : le propriétaire du crâne peut **déduire** partiellement (ex. si le Challenger joue encore agressivement ensuite…). Pas un problème moteur, juste une confirmation de filtrage : implémenté par `DiscDiscarded.disc`, envoyé uniquement au Challenger ([spec_protocole.md](spec_protocole.md) §8.2).

### 8.3 ⚠️ Double élimination simultanée
Scénario : le Challenger retourne le crâne d'un adversaire **dont c'était le dernier disque** (crâne solitaire → adversaire éliminé) **et** perd lui-même son dernier disque à la défausse (→ Challenger éliminé). La règle dit « le joueur chez qui le crâne a été retourné devient premier joueur » — mais il est éliminé ! Non couvert officiellement.
**Décision v1 (flag `double_elimination_first_player`)** : seule la valeur `next_after_challenger` est acceptée ; le premier joueur est le prochain joueur non éliminé dans le sens horaire après le Challenger ([spec_protocole.md](spec_protocole.md) §6.4). Les alternatives (`challenger_designates`, `skull_owner_designates`) sont réservées pour une évolution ultérieure : leur flux d'état (acteur attendu, transition) devra être spécifié ici avant activation. Si le Challenger et le propriétaire du crâne étaient les deux derniers joueurs non éliminés, aucun survivant ne reste : la partie se termine en `draw` (§4.10).

### 8.4 ⚠️ Partie sans fin théorique si `lone_skull_elimination` désactivé — **sans objet en v1**
Deux joueurs à un seul crâne chacun peuvent passer éternellement. En v1, `lone_skull_elimination=false` est retiré de `RulesConfig` ([spec_protocole.md](spec_protocole.md) §6.4) : la règle du crâne solitaire est toujours active, ce qui garantit la terminaison des parties sans plafond de manches. Le cas reste documenté pour une éventuelle réactivation ultérieure ; il faudrait alors un plafond de manches côté serveur.

### 8.5 Le nombre de disques en main est-il public ? — **tranché : oui**
Physiquement, les disques en main sont cachés derrière/tenus — leur **nombre** n'est pas explicitement public dans les règles, mais il est en grande partie déductible du nombre de pertes subies (publiques). Décision v1 : le nombre exact est **public** et exposé dans la vue par `players[].hand_count` ([spec_protocole.md](spec_protocole.md) §7.3) ; le contenu de la main reste privé au propriétaire (`self.hand`). Plus simple, quasi équivalent à la déduction naturelle, et cohérent avec un client sans calcul de règle. Pas de flag `[EXT]` en v1.

### 8.6 Reconnexion / joueur absent
Hors scope moteur (le moteur ne connaît pas le temps). En v1, [spec_session.md](spec_session.md) §3-4 définit : délai de grâce de 60 s après déconnexion puis forfait automatique (`Forfeit`), message explicite `forfeit`, timers de grâce suspendus si aucun joueur non éliminé n'est connecté, TTL de room 30 min sans joueur non éliminé connecté en `IN_GAME` (ou sans membre connecté en `LOBBY`). Contrainte de conception : **tout état attendant un acteur unique doit pouvoir être mis en pause indéfiniment** — ce qui est naturel dans cette machine puisque rien ne progresse sans action.

### 8.7 Ordre de résolution si plusieurs événements de fin coïncident
Ex. : le Challenger atteint son pari (victoire de défi → il gagne) **au moment même** où il ne resterait qu'un survivant ? En pratique impossible de coïncider sur le même disque, mais l'ordre de vérification de `ROUND_END` (succès d'abord, survivants ensuite) est fixé arbitrairement — cohérent avec l'esprit des règles.

---

## 9. Hors périmètre

**Couverts par d'autres specs :**

- Protocole réseau, vues filtrées, comptes, lobby/rooms → [spec_protocole.md](spec_protocole.md).
- Timeouts, joueurs absents, forfait, cycle de room, TTL → [spec_session.md](spec_session.md).
- Persistance (comptes, jetons, réinitialisation) → [spec_persistance.md](spec_persistance.md).
- Client Godot (rendu 2D, mobile) → [spec_client_godot.md](spec_client_godot.md).

**Hors v1 / à venir :**

- IA / bots, spectateurs, replays.
- Historique et statistiques.
- Design/UX, graphismes, sons.
- Exploitation (déploiement, sauvegardes, supervision) → [ops.md](ops.md).
