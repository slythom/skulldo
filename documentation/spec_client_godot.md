# Spec — Client Godot skulldo

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Périmètre :** architecture du client Godot 4.8, écrans, machine d'état UI, consommation du protocole, reconnexion, stockage du jeton, animations/feedback, ergonomie mobile paysage, tests GUT.
> **Références :** [spec_archi.md](spec_archi.md) · [spec_protocole.md](spec_protocole.md) · [spec_session.md](spec_session.md) · [spec_persistance.md](spec_persistance.md) · [spec_tests.md](spec_tests.md)

**Décisions structurantes actées :**

- Cible principale : **mobile en paysage** (téléphone/tablette), tactile ; le projet reste exécutable en fenêtre sur desktop pour le développement et les tests.
- Jeton de session stocké dans le **keystore de la plateforme** (Android Keystore en priorité pour la v1 ; Keychain iOS ultérieurement), derrière une abstraction `TokenStore`.
- Tests automatisés avec **GUT** (Godot Unit Test), exécutables en headless.
- Interface en **français uniquement** en v1, avec des clés de traduction centralisées pour ajouter d'autres langues plus tard.
- Le client est une **vue pure** : aucune règle de jeu, aucun état métier autoritaire, aucune reconstruction à partir des événements.

---

## 1. Principes

### 1.1 Vue pure, serveur autoritaire

- Le client ne calcule jamais la légalité d'une action : il affiche les `legal_actions` fournies dans `view` et envoie l'action choisie.
- Le client ne déduit jamais d'information cachée (main d'un autre, contenu/ordre des piles, nature d'un disque défaussé).
- À réception d'une `view`, le client **remplace** son état de jeu par ce snapshot. Il ne fusionne pas, ne patche pas, ne rejoue pas les événements manqués.
- Les `event` servent uniquement au feedback (animations, sons, bannières) ; s'ils sont ignorés ou perdus, l'état reste correct.

### 1.2 Séparation cœur / scènes

- **Cœur (`core/`)** : logique client pure, sans dépendance à la scène : construction/lecture de messages, routage d'état, politique de reconnexion, mapping des codes d'erreur, file d'événements, abstraction `TokenStore`. Testable avec GUT sans lancer de scène.
- **Scènes (`scenes/`, `ui/`)** : affichage et interaction uniquement ; elles lisent l'état du cœur et émettent des intentions. Aucune règle de jeu dans un script de `Control`/`Node2D`.
- **Réseau (`autoload/net_client.gd`)** : WebSocket, JSON, heartbeat, reconnexion ; il ne connaît pas les écrans.

### 1.3 Mobile paysage d'abord

- Orientation verrouillée en paysage sur mobile (`display/window/handheld/orientation = landscape`).
- Toutes les interactions sont utilisables au doigt (cibles tactiles ≥ 44 px logiques) ; la souris fonctionne aussi (desktop/dev).
- Interface adaptative : zones sûres (encoches, coins arrondis), tailles relatives via `Control`/`Container`, pas de positionnement absolu figé.
- Le projet reste jouable en fenêtre sur desktop pour le développement (même résolution de référence, redimensionnable).

### 1.4 Textes et i18n

- Tous les textes affichés passent par des clés (`UI_...`) définies dans un fichier central (`ui/strings.gd` ou ressource de traduction).
- En v1, une seule locale `fr` ; aucune chaîne en dur dans les scènes/scénarios.
- Les messages d'erreur serveur ne sont jamais affichés tels quels : le client mappe le `code` stable vers un texte français local (`error_codes.gd`), avec un texte générique de secours pour un code inconnu.

---

## 2. Architecture du projet Godot

```text
client/
  project.godot
  addons/gut/                  # addon de test (sous-module ou copie versionnée)
  autoload/
    net_client.gd              # WebSocketPeer, JSON, heartbeat, reconnexion
    app.gd                     # état d'auth, room courante, routage d'écrans
    game_store.gd              # dernière view, seq, file d'événements
  core/
    protocol.gd                # construction/lecture des messages (enveloppes)
    error_codes.gd             # mapping code -> texte français
    reconnect_policy.gd        # backoff, codes de fermeture
    token_store.gd             # interface TokenStore
    event_queue.gd             # file d'événements, vidage au resync
  platform/
    token_store_android.gd     # Android Keystore (priorité v1, plugin/GDExtension)
    token_store_ios.gd         # Keychain iOS (phase ultérieure)
    token_store_desktop.gd     # fallback développement (user://), voir §4.2
  scenes/
    main.tscn                  # racine : écran courant + overlays
    screens/
      boot_screen.tscn
      login_screen.tscn
      register_screen.tscn
      reset_request_screen.tscn
      reset_confirm_screen.tscn
      lobby_screen.tscn        # accueil : créer/rejoindre
      room_screen.tscn         # salle d'attente
      game_screen.tscn         # plateau + actions
      results_screen.tscn      # fin de partie (ou overlay)
    components/
      player_panel.tscn
      mat_view.tscn
      disc_view.tscn
      hand_view.tscn
      action_bar.tscn
      bid_dialog.tscn
      challenge_dialog.tscn
      target_picker.tscn
      discard_picker.tscn
      error_toast.tscn
      connection_banner.tscn
      confirm_dialog.tscn
  ui/
    theme.tres
    strings.gd                 # clés -> textes français
  tests/
    unit/
    integration/
```

- Les **autoloads** sont limités à trois : `NetClient`, `App`, `GameStore`. Toute nouvelle dépendance globale doit être justifiée.
- Les scènes communiquent par signaux et via `App`/`GameStore` ; pas d'accès direct d'une scène à `WebSocketPeer`.
- Les composants (`components/`) sont réutilisables et sans état métier : ils reçoivent des données en paramètres et émettent des signaux.

---

## 3. Machine d'état de l'application

```mermaid
stateDiagram-v2
    [*] --> BOOT
    BOOT --> CONNECTING : ouverture WebSocket
    CONNECTING --> LOGIN : welcome sans compte
    CONNECTING --> LOBBY_HOME : welcome avec compte, hors room
    CONNECTING --> ROOM : welcome avec compte, room LOBBY
    CONNECTING --> GAME : welcome avec compte, room IN_GAME + view
    LOGIN --> REGISTER : créer un compte
    LOGIN --> RESET_REQUEST : mot de passe oublié
    REGISTER --> LOBBY_HOME : session
    LOGIN --> LOBBY_HOME : session
    RESET_REQUEST --> RESET_CONFIRM : email demandé
    RESET_CONFIRM --> LOGIN : mot de passe changé
    LOBBY_HOME --> ROOM : create_room / join_room
    ROOM --> LOBBY_HOME : leave / kicked / room détruite
    ROOM --> GAME : start_game + view
    GAME --> RESULTS : view GAME_END
    RESULTS --> ROOM : room repassée en LOBBY
    GAME --> LOBBY_HOME : room détruite
```

- L'état d'écran est dérivé des messages serveur (`welcome`, `session`, `room`, `room_left`, `view`), jamais d'une supposition locale.
- **Priorité de routage** au démarrage/reconnexion :
  1. `welcome.account == null` → écran de connexion ;
  2. `account != null` et pas de `room` → `LOBBY_HOME` ;
  3. `room.state == LOBBY` → `ROOM` ;
  4. `room.state == IN_GAME` et `view.state == GAME_END` → `RESULTS` ;
  5. `room.state == IN_GAME` → `GAME`.
- Une déconnexion n'efface pas l'écran courant : un overlay/bannière de reconnexion s'affiche par-dessus ; à la reprise, les snapshots `room` + `view` restaurent l'écran correct.
- `room_left` (`left`, `kicked` ou `room_closed`) → retour à `LOBBY_HOME` avec un message adapté ; `room_closed` indique une room détruite par TTL.

---

## 4. Réseau, authentification, session

### 4.1 WebSocket et messages

- Transport : `WebSocketPeer` de Godot, URL configurable (`ws://` en dev, `wss://` en production), frames texte JSON uniquement.
- Boucle : `poll()` dans `_process` ; lecture des paquets `WebSocketPeer.PACKET_TEXT` ; un JSON par message ; décodage et dispatch par `type`.
- Envoi : un objet JSON par message, avec `id` croissant pour les requêtes corrélables (`action`, `forfeit`, `ping`).
- Messages serveur traités : `welcome`, `session`, `room`, `room_left`, `view`, `event`, `error`, `ping`, `pong`.
- Réponse à un `ping` serveur : `pong` immédiat avec le même `id` ; le client envoie `ping` après 20 s sans trafic.
- Champs inconnus ignorés ; `kind` d'événement inconnu ignoré ; `type` inconnu ignoré sans crash (journal de débogage).
- Taille max 16 Kio côté client comme côté serveur ; un message trop gros est un bug (jamais généré par le client).

### 4.2 Jeton de session et `TokenStore`

Interface (GDScript) :

```text
TokenStore
  save(token: String) -> bool
  load() -> String        # "" si absent
  clear() -> void
```

- **Mobile** : implémentation native dans le keystore de la plateforme :
  - Android (priorité v1) : Android Keystore (éventuellement via chiffrement d'un fichier/SharedPreferences avec une clé Keystore) via plugin ou GDExtension ;
  - iOS (phase ultérieure) : Keychain via plugin ou GDExtension, même interface `TokenStore`.
- **Desktop (développement)** : fallback fichier `user://session.cfg` avec permissions restreintes, autorisé uniquement en build de développement (avertissement explicite) ; en production desktop, utiliser le keystore de l'OS ou ne pas persister.
- Le jeton n'est jamais logué, jamais affiché, jamais mis dans une URL.
- À la réception de `session` avec `token` : sauvegarde via `TokenStore` ; à `logout` ou `session` sans token : `clear()` ; à `welcome.account == null` alors qu'un jeton était chargé : `clear()` (jeton expiré/révoqué).

### 4.3 Connexion, inscription, réinitialisation

- **Login** : champs `identifier` (pseudo ou email) et `password` masqué ; bouton désactivé pendant l'envoi ; erreurs `INVALID_CREDENTIALS` affichées sans indiquer si le compte existe ; liens vers inscription et mot de passe oublié.
- **Register** : `username`, `email`, `password` (+ confirmation locale du mot de passe) ; validation côté client indicative (longueurs, format email) ; le serveur reste l'autorité ; erreurs `INVALID_USERNAME`, `INVALID_EMAIL`, `INVALID_PASSWORD`, `USERNAME_TAKEN`, `EMAIL_TAKEN`.
- **Mot de passe oublié** : saisie de l'email → message générique « Si un compte existe pour cet email, un lien a été envoyé » (toujours le même, cf. `spec_persistance.md` §6.3) ; écran de confirmation pour saisir le jeton reçu par email + nouveau mot de passe (+ confirmation) ; succès → retour à l'écran de connexion, aucun login automatique. Si la connexion était authentifiée au moment du reset, le serveur renvoie `session { account: null }` après `password_reset` : le client vide son état d'authentification et revient à l'écran de connexion.
- **Logout** : disponible uniquement hors room (ou en `LOBBY` après avoir quitté) ; efface le jeton et ramène à l'écran de connexion. En partie, l'action est masquée/désactivée.

### 4.4 Reconnexion

- Sur fermeture de la WebSocket (hors `logout` volontaire) : afficher la bannière/overlay de reconnexion, conserver le jeton, lancer une politique de backoff.
- Backoff : `1 s, 2 s, 4 s, 8 s, 16 s, 30 s` (plafond 30 s) avec gigue légère ; réinitialisé après une connexion réussie (`welcome`).
- À la reconnexion : `hello` avec le jeton ; le serveur répond `welcome` puis `room` et éventuellement `view` ; le client remplace son état et **vide la file d'événements en attente** (pas de rejeu, animations sautées pour coller à l'état).
- Une action en attente (`pending_action_id`) est annulée à la déconnexion : le client attend la `view` de resynchronisation avant de réactiver les actions (les actions ne sont pas idempotentes).
- Codes de fermeture :
  - `4002` (session remplacée) : **ne pas** se reconnecter automatiquement ; afficher « session ouverte sur un autre appareil » et revenir à l'écran de connexion ;
  - `4003` (session révoquée, ex. mot de passe réinitialisé) : effacer le jeton local, **ne pas** se reconnecter automatiquement ; afficher « session expirée, reconnectez-vous » et revenir à l'écran de connexion ;
  - `4001` (protocole non supporté) : message « mise à jour requise », pas de reconnexion automatique ;
  - `1001` (serveur en arrêt) et coupures réseau : reconnexion avec backoff ;
  - `1000` : traiter comme déconnexion normale (reconnexion si le joueur était en session).
- **Application en arrière-plan / reprise mobile** : au retour au premier plan, si la WebSocket est fermée ou en erreur, relancer immédiatement la reconnexion (le serveur accorde 60 s de grâce, `spec_session.md` §3) ; sinon envoyer un `ping` pour vérifier la connexion.

### 4.5 Gestion d'une action

1. L'interface n'expose que les actions de `self.legal_actions` (et uniquement si le joueur est acteur attendu).
2. Au clic : désactiver l'action (`pending_action_id = id`), construire `{ "type": "action", "id": ..., "action": ..., "args": ... }`, envoyer.
3. Ne **pas** modifier l'état local en attendant la réponse.
4. À la réception :
   - `view` : appliquer le snapshot (remplace l'état), vider `pending_action_id`, réactiver les actions ;
   - `error` : afficher le message localisé du `code`, puis appliquer la `view` de resynchronisation envoyée par le serveur, vider `pending_action_id`.
5. Un seul `action` en vol à la fois ; les clics répétés sont ignorés tant qu'une action est en attente.
6. `forfeit` : bouton séparé avec confirmation explicite (« abandonner = élimination immédiate ») ; même mécanisme d'identifiant/en attente ; après succès, l'interface passe en mode spectateur (aucune action, `self.legal_actions` vide).

---

## 5. Écrans et composants

### 5.1 Boot / connexion

- `BootScreen` : logo/titre, état « connexion… », gestion d'erreur réseau avec bouton réessayer.
- `LoginScreen`, `RegisterScreen`, `ResetRequestScreen`, `ResetConfirmScreen` : formulaires simples, clavier mobile adapté (`LineEdit` avec `virtual_keyboard_type`), gestion du focus, messages d'erreur sous les champs ou en toast.

### 5.2 Accueil (`LobbyScreen`)

- Affiche le pseudo et l'email du compte, bouton déconnexion.
- **Créer une room** : bouton principal ; panneau avancé pour les règles maison configurables (`last_chance_disc`) avec valeur par défaut ; `challenges_to_win` est fixé à 2 en v1 (pas de sélecteur) ; `double_elimination_first_player` n'a qu'une valeur en v1 (`next_after_challenger`, pas de sélecteur nécessaire) ; pas de `lone_skull_elimination` (retiré en v1).
- **Rejoindre une room** : champ code à 6 caractères (saisie automatiquement en majuscules), bouton rejoindre.
- Gestion des erreurs : `ROOM_NOT_FOUND`, `ROOM_FULL`, `ROOM_IN_GAME`, `ALREADY_IN_ROOM`, `SERVER_BUSY`, `RATE_LIMITED`.

### 5.3 Salle d'attente (`RoomScreen`)

- Affiche : code de room (lisible/copiable), état, hôte, liste des joueurs avec présence (`connected`) et badge hôte, règles effectives, nombre de joueurs (`n/6`).
- **Hôte** : modifier les règles (`update_room`), exclure un joueur (`kick_player`), lancer la partie (`start_game`, actif si 3–6 joueurs tous connectés) ; option de premier joueur ? (le serveur tire au hasard par défaut ; pas d'UI obligatoire en v1).
- **Tous** : quitter la room (`leave_room`) avec confirmation.
- Mise à jour en temps réel via les snapshots `room` ; aucune gestion locale des sièges.
- À réception d'une `view`/`room IN_GAME`, transition automatique vers `GameScreen`.

### 5.4 Plateau (`GameScreen`)

**Affichage de l'état public** (depuis `view`) :

- Autour de la table : un `PlayerPanel` par joueur (`players[]`) — pseudo, tapis (`mat_flipped` / `challenges_won`), disques sur le tapis (`stack_count`), disques en main (`hand_count`), éliminé (`eliminated`), indicateur de tour/acteur attendu (`expected_actors`).
- Au centre : disques posés (visuels par tapis), disques retournés (`table.revealed`), affichage du défi (`table.challenger`, `target`), enchères (`table.bidding` : `current_bid`, `current_bidder`, `passed`), pénalité (`table.penalty`), disque Dernière chance (`table.last_chance`).
- **Main du joueur** : uniquement `self.hand` (disques du joueur, face visible pour lui).
- **Piles adverses et propre pile** : jamais le contenu, uniquement les compteurs ; les disques retournés sont publics dans `table.revealed`.
- **Pénalité** : en crâne adverse, afficher `penalty.spread_count` disques face cachée numérotés/positionnés pour que le propriétaire du crâne choisisse un `index` ; en crâne propre, afficher les disques rassemblés (`self.hand`) pour choisir un type (`ChooseDiscToDiscard`).

**Barre d'actions (`ActionBar`)** :

- Construite exclusivement depuis `self.legal_actions` ; chaque action a un composant de saisie adapté aux contraintes :
  - `enum` → sélecteur/boutons (types de disques, cibles, joueurs) ;
  - `min`/`max` → stepper ou curseur borné (`StartChallenge`, `Bid`) ;
  - `args: {}` → bouton direct (`Pass`, `RevealNextOwnDisc`, `TakeLastChance`, `RefuseLastChance`).
- Aucun bouton pour une action absente de `legal_actions`.
- Si `legal_actions` est vide et `expected_actors` contient un autre joueur : afficher « En attente de <pseudo>… ».
- En `ROUND_PREP`, un joueur ayant déjà posé n'a plus d'action ; afficher l'attente des autres.
- Bouton **Abandonner** (`forfeit`) distinct, avec confirmation, visible pour un joueur non éliminé pendant la partie.

**Bannières / overlays** :

- Bannière de tour / « À vous de jouer ».
- Toast d'erreur pour les `error`.
- Overlay de reconnexion.
- Écran/overlay de fin de partie (`RESULTS`) : vainqueur (`winner`), raison (`end_reason`, miroir de `GameEnded.reason`), scores (`challenges_won`), éliminés ; reste affiché jusqu'à la réception de `room` en `LOBBY` (l'UI garde localement le dernier résultat), puis retour à `RoomScreen` (rematch possible par l'hôte).

### 5.5 Accessibilité et ergonomie

- Cibles tactiles suffisamment grandes, contrastes lisibles, textes non tronqués en paysage sur petit téléphone.
- Option « animations réduites » (sauter les animations, afficher directement la `view`) et option « sons coupés » dans un menu simple ou un réglage persistant (`user://settings.cfg`).
- Pas d'interaction dépendant du survol (hover) : tout doit être accessible au toucher.
- Zones sûres : marges via `DisplayServer.get_display_safe_area()` / `Control` ancrés, pour encoches et barres système.

---

## 6. Événements et animations

- `GameStore` reçoit les `event` dans l'ordre (même `seq` que la `view`), les met dans une file et émet un signal pour chaque événement ; la `view` est appliquée immédiatement (l'état affiché est toujours celui du dernier snapshot).
- Les animations sont **cosmétiques** : elles ne bloquent jamais l'application de la `view` ni l'affichage des actions ; si la file est vidée (reconnexion, resync, « animations réduites »), l'UI saute à l'état courant.
- Si plusieurs événements arrivent dans la même transition, les jouer dans l'ordre de réception.

| Événement | Feedback prévu (v1 ou juice) |
|---|---|
| `GameStarted`, `RoundStarted` | Bannière « Manche N », réinitialisation visuelle du plateau |
| `InitialDiscPlaced`, `DiscPlaced` | Animation de pose de disque face cachée + son ; ne révèle jamais la face |
| `ChallengeStarted` | Bannière de défi, jeton visuel sur le lanceur |
| `BidPlaced`, `Passed` | Bulle d'enchère / indication « passé » |
| `BiddingEnded` | Mise en avant du Challenger et du montant |
| `DiscRevealed` | Retournement du disque avec sa face (`flower`/`skull`/`last_chance`), son dédié ; crâne = effet marquant |
| `ChallengeSucceeded` | Retournement du tapis du Challenger (côté fleur) |
| `ChallengeFailed` | Effet crâne / secousse |
| `DiscDiscarded` | Défausse ; si le joueur courant est le Challenger et que `disc` est présent, afficher le disque perdu (privé) ; sinon ne rien révéler |
| `PlayerEliminated` | Retrait/atténuation du tapis et du panneau joueur ; raison `forfeit`/`no_discs`/`lone_skull` peut être affichée |
| `LastChanceOffered`, `LastChanceTaken`, `LastChanceRefused` | Mise en avant du disque central, prise ou refus |
| `FirstPlayerDesignated` | Mise en avant du nouveau premier joueur |
| `RoundEnded` | Bannière de fin de manche ; `result: "aborted"` = « manche annulée » ; pas de résultat de défi |
| `GameEnded` | Transition vers l'écran de résultats |

- Les `event` ne contiennent jamais l'information cachée côté client ; le client n'a pas à re-filtrer (le serveur le fait) mais ne doit jamais afficher un champ absent.
- Les animations sont découplées du réseau : un `AnimationPlayer`/Tween par composant, file centrale pour l'ordre ; une nouvelle `view` ne coupe pas nécessairement l'animation en cours, sauf resync/reconnexion.

---

## 7. Configuration

| Élément | Valeur |
|---|---|
| URL serveur (dev) | `ws://localhost:8080/ws` |
| URL serveur (prod) | `wss://<host>/ws` |
| Source de configuration | Constante de build / fichier `user://config.cfg` (dev) ; pas de secret embarqué |
| Langue | `fr` en v1 (structure i18n prête) |
| Orientation mobile | paysage verrouillé |
| Résolution de référence | 1280×720 ou 1920×1080 avec `stretch_mode = canvas_items`, `aspect = expand` (à ajuster à l'implémentation) |
| Stockage jeton | `TokenStore` keystore plateforme (Android prioritaire v1 ; iOS ultérieur ; fallback dev desktop : `user://session.cfg`) |
| Réglages locaux | `user://settings.cfg` (sons, animations réduites) |

- Aucun mot de passe n'est stocké, même en option « se souvenir de moi » (seul le jeton l'est).
- Le client ne contient aucun secret serveur (SMTP, base, etc.).

---

## 8. Tests GUT

- Addon **GUT** dans `client/addons/gut/` (versionné) ; tests dans `client/tests/`.
- Exécution headless en CI/local :
  ```bash
  godot --headless --path client -s addons/gut/gut_cmdln.gd -gdir=res://tests/unit -gexit
  ```
  (adapter le chemin/arguments à la version de GUT retenue).
- **Tests unitaires (`tests/unit/`)** — cœur pur, sans scène ni réseau réel :
  - `protocol.gd` : construction des messages (`hello`, `register`, `login`, `action`, `forfeit`, `ping`/`pong`, reset), sérialisation JSON, lecture des messages serveur, champs inconnus ignorés, `kind` inconnu ignoré ;
  - `error_codes.gd` : mapping de chaque code connu vers un texte français, code inconnu → texte générique ;
  - `reconnect_policy.gd` : séquence de backoff, plafond, réinitialisation, non-reconnexion sur `4002`/`4003`/`4001` ;
  - `app.gd` / routage : priorité des écrans selon `welcome`, `room`, `view` (auth, lobby, room, game, results) ;
  - `game_store.gd` : remplacement complet de la vue, `seq`, file d'événements, vidage au resync ;
  - `token_store.gd` : sauvegarde/lecture/effacement via fake ;
  - actions : un seul `action` en vol, pas de mutation locale, réactivation sur `view`/`error`.
- **Tests d'intégration de scènes (`tests/integration/`)** — avec `NetClient` factice injecté :
  - formulaires login/register/reset : messages envoyés et erreurs affichées ;
  - `RoomScreen` : contrôles hôte vs invité, start désactivé si < 3 joueurs ou déconnecté ;
  - `GameScreen` : les boutons correspondent exactement à `self.legal_actions` ; aucune action affichée pour un joueur non attendu ; la main adverse et les piles ne sont jamais affichées ; `PickDiscToDiscard` expose `spread_count` positions ; `ChooseDiscToDiscard` expose les types du tas ;
  - `DiscDiscarded` : le type n'est affiché que si le joueur courant est le Challenger et que `disc` est présent ;
  - reconnexion : overlay, vidage de la file d'événements, reprise sur `room` + `view` ;
  - résultats : `GAME_END` puis `room` en `LOBBY` → retour salle d'attente.
- **Pas de tests réseau réels dans GUT** : les scénarios bout en bout serveur+client restent couverts côté serveur (`spec_tests.md` §4.6) ; un test manuel avec deux clients Godot sert de recette.
- Aucun `await get_tree().create_timer(...)` long dans les tests ; utiliser des signaux/trames simulées et `await` sur des signaux émis immédiatement.

---

## 9. Anti-patterns et garde-fous

- **Calculer une règle côté client** (bornes d'enchère, cibles légales, élimination) : toujours lire `legal_actions`/`expected_actors`.
- **Afficher le contenu d'une pile** (même la sienne) ou la main d'un autre joueur : seuls `self.hand`, `stack_count`, `hand_count`, `revealed` existent.
- **Appliquer les événements pour modifier l'état** : seule la `view` modifie `GameStore`.
- **Rejouer automatiquement une action** après coupure ou timeout : attendre la `view` de resync.
- **Ouvrir plusieurs actions en parallèle** : une seule action en vol.
- **Stocker le jeton en clair dans les logs** ou dans un fichier non prévu.
- **Chaînes en dur dans les scènes** : passer par les clés de `ui/strings.gd`.
- **Se reconnecter après `4002`/`4003`/`4001`** : afficher l'état approprié et s'arrêter.
- **Supposer que les animations pilotent l'état** : l'état est toujours piloté par la `view`.

---

## 10. Phasage suggéré

1. **Socle** : `NetClient`, `protocol.gd`, `TokenStore` (mock + desktop fallback), `App`, `GameStore`, écrans login/register/reset.
2. **Lobby/rooms** : écrans accueil et salle d'attente, création/rejoindre, règles, hôte, start.
3. **Plateau minimal** : affichage de `view`, `ActionBar` générée depuis `legal_actions`, actions de base, gestion des erreurs, fin de partie.
4. **Reconnexion et forfait** : backoff, overlay, resync sans rejeu, `forfeit`, mode spectateur.
5. **Juice** : animations/sons pilotés par les événements, bannières, retours visuels, option animations réduites.
6. **Mobile** : adaptation paysage/encoches, keystore natif Android (priorité v1), puis iOS (ultérieur), tests GUT en CI headless, exports.

---

## 11. Hors périmètre et points ouverts

- **Règles de jeu côté client** : interdites ; toute logique vient du serveur.
- **Mode hors ligne / solo local** : non prévu.
- **Spectateurs, replays, bots** : hors v1.
- **3D** : hors périmètre (2D).
- **Autres langues** : structure i18n prête, mais seule `fr` en v1.
- **Choix exact du plugin/GDExtension de keystore Android** : à trancher au début de la phase client via un spike Android ; iOS (Keychain) est traité ultérieurement avec la même interface `TokenStore`.
- **Direction artistique, thème, sons et assets** : à définir dans une spec design/UX ultérieure.
- **Export web** : non prévu en v1.
- **Tests E2E client+serveur automatisés** : hors v1 ; recette manuelle via deux clients.
