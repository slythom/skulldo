# Spec — Architecture skulldo

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Référence règles :** [regles_skull.md](regles_skull.md)
> **Référence moteur :** [spec_moteur.md](spec_moteur.md)
> **Référence protocole :** [spec_protocole.md](spec_protocole.md)
> **Référence session :** [spec_session.md](spec_session.md)
> **Référence persistance :** [spec_persistance.md](spec_persistance.md)
> **Référence tests :** [spec_tests.md](spec_tests.md)
> **Référence client :** [spec_client_godot.md](spec_client_godot.md)
> **Référence exploitation :** [ops.md](ops.md)

---

## 1. Vue d'ensemble

```
┌─────────────────────────────────────────────────────────┐
│                    Serveur (Go)                          │
│                                                          │
│  ┌────────────┐   ┌──────────────┐   ┌────────────────┐  │
│  │   Lobby    │   │ Protocole WS │   │ Session/Room   │  │
│  │ (rooms,    │──▶│ (actions in, │──▶│ (timeouts,     │  │
│  │  comptes)  │   │  vues/events │   │  déconnexions) │  │
│  └────────────┘   │  out)        │   └───────┬────────┘  │
│                   └──────────────┘           │           │
│                          │                    ▼           │
│                          │            ┌────────────────┐  │
│                          │            │  Moteur Skull  │  │
│                          │            │  (machine à    │  │
│                          │            │   états pure)  │  │
│                          │            └────────────────┘  │
└──────────────────────────┼────────────────────────────────┘
                           │ WebSocket (JSON)
              ┌────────────┼────────────┐
              ▼            ▼            ▼
        ┌──────────┐ ┌──────────┐ ┌──────────┐
        │ Client A │ │ Client B │ │ Client C │
        │ (Godot)  │ │ (Godot)  │ │ (Godot)  │
        └──────────┘ └──────────┘ └──────────┘
```

**Principe fondateur :** le moteur est une machine à états pure ([spec_moteur.md](spec_moteur.md) §1.1). Il ne connaît ni réseau, ni temps, ni rendu. Le serveur est son unique client ; les clients Godot ne voient que des **vues filtrées** et n'envoient que des **actions**.

## 2. Stack

| Couche | Technologie | Rationale |
|---|---|---|
| Moteur de jeu | **Go** | Pur, testable, aucun I/O ; les invariants du §7 de la spec moteur deviennent des tests unitaires. Compile aussi en WASM si un mode solo local est souhaité plus tard. |
| Serveur | **Go** (net/http + websocket) | Même langage que le moteur — un seul binaire, un seul `go.mod`. |
| Client | **Godot 4.8** (GDScript) | Moteur 2D natif, exports iOS/Android propres, écosystème et assets larges. Le client est une **vue** : aucun état de jeu métier. |
| Protocole | **WebSocket + JSON** | Simple à debugger. À migrer en binaire/MessagePack plus tard si besoin perf (non requis pour un jeu de plateau). |
| Persistance | **SQLite** ([spec_persistance.md](spec_persistance.md)) | Fichier local, driver pur Go, mono-instance ; comptes + jetons en v1, historique/statistiques plus tard. |

## 3. Découpage du serveur

```
cmd/skulldo-server/     # point d'entrée, wiring
internal/
  engine/               # machine à états pure — AUCUNE dépendance réseau/temps
    skull.go            # Game, Player, Disc, RulesConfig
    states.go           # états et transitions
    events.go           # événements émis
    engine_test.go      # invariants §7
  protocol/             # sérialisation actions/événements/vues (JSON ⇄ types)
  session/              # room = partie en cours, timeouts, joueurs absents
  lobby/                # salle d'attente (paquet séparé) : création/rejoindre, hôte, règles, présence
  view/                 # filtrage par joueur (information cachée §1.4)
  store/                # persistance SQLite (comptes, jetons — spec_persistance.md)
  mail/                 # envoi SMTP des emails de réinitialisation
  version/              # version et commit de build (ldflags)
  testutil/             # helpers de test uniquement (horloge, SMTP, WS, scénarios)
  server/               # tests E2E uniquement (httptest + clients WebSocket)
```

Règles de dépendance strictes :

- `engine` n'importe **rien** d'autre que la stdlib.
- `session` connaît `engine` et `protocol`, jamais l'inverse.
- `view` est la **seule** couche qui produit ce que voient les clients — le filtrage d'information cachée (§5.5 de la spec moteur) vit ici et nulle part ailleurs.
- `lobby` est un paquet séparé : il porte les règles de salle d'attente (création, join, leave, kick, update, conditions de `start_game`) ; `session` orchestre la room, la partie et les timers ; `lobby` peut connaître `protocol` et `store` ; il n'importe ni `engine` ni `session`.
- `store` et `mail` ne connaissent ni `engine` ni `protocol` ; `session` les orchestre.

## 4. Contrat client ↔ serveur

Le contrat complet (transport WebSocket, comptes, lobby/rooms, actions, événements, vues, erreurs, versionnement) est spécifié dans [spec_protocole.md](spec_protocole.md). Rappel des principes :

- **Client → serveur** : `hello`, comptes, lobby/rooms, puis `action` (`{ "type": "action", "action": "StartChallenge", "args": { "n": 3 } }`). L'acteur est déduit de la session, jamais du payload.
- **Serveur → client** : snapshots complets `view` filtrés par joueur (après chaque action), `event` non autoritaires pour l'animation/feedback, ainsi que `room`, `session`, `welcome`, `error`.
- Chaque client reçoit **sa** vue filtrée : sa main, les infos publiques, jamais la main/pile des autres (visibilité : [spec_moteur.md](spec_moteur.md) §5.5 ; filtrage : [spec_protocole.md](spec_protocole.md) §7.6).
- Les événements publics ne révèlent jamais la nature d'un disque caché (invariant §7.10).
- `view` porte un `seq` monotone par room ; pour une même action, les `event` précèdent la `view`.

## 5. Responsabilités du client Godot

- Rendu 2D : tapis, disques, jetons défis, UI.
- Animations et "game feel" pilotées par les événements (pose, révélation, crâne retourné, défausse).
- Reconnexion : l'état complet est dans la `view` — le client peut se reconstruire à tout moment.
- Aucun calcul de règle. Toute la logique de décision vient du serveur.

## 6. Responsabilités hors moteur côté serveur

Ce que la spec moteur exclut explicitement mais que le serveur doit couvrir :

| Sujet | Décision |
|---|---|
| Timeouts / joueur absent | Délai de grâce de 60 s (configurable) après déconnexion puis forfait automatique ; message explicite `forfeit` ; timers suspendus si aucun joueur non éliminé n'est connecté ; TTL de room 30 min sans joueur non éliminé connecté en `IN_GAME` (ou sans membre connecté en `LOBBY`) ([spec_session.md](spec_session.md) §2-4). |
| Partie sans fin (§8.4) | Sans objet en v1 : `lone_skull_elimination=false` est retiré de `RulesConfig` ; la règle du crâne solitaire est toujours active, ce qui garantit la terminaison sans plafond de manches. |
| Lobby / rooms / comptes | Protocole et messages couverts par [spec_protocole.md](spec_protocole.md) ; cycle de vie des rooms et timers par [spec_session.md](spec_session.md) ; persistance par [spec_persistance.md](spec_persistance.md). |
| Règles maison | Passées via `RulesConfig` figée au démarrage de partie (§1.3). |

## 7. Phases de réalisation suggérées

> **Roadmap détaillée tâche par tâche :** [ROADMAP.md](../ROADMAP.md).

1. **Moteur Go** : implémenter `spec_moteur.md`, tests des invariants §7 et propriétés `rapid` ([spec_tests.md](spec_tests.md)). Aucun réseau.
2. **Persistance SQLite** : schéma, migrations, comptes, jetons, réinitialisation email ([spec_persistance.md](spec_persistance.md)).
3. **Protocole + session** : WebSocket, rooms, actions → événements → vues, grâce/forfait, arrêt propre ([spec_protocole.md](spec_protocole.md), [spec_session.md](spec_session.md)).
4. **Client Godot minimal** : plateau, poser/révéler, débogage via deux clients ([spec_client_godot.md](spec_client_godot.md)).
5. **Juice** : animations, particules, sons.
6. **Packaging mobile et exploitation** : exports Godot, configuration serveur, sauvegardes, supervision ([ops.md](ops.md)).

## 8. Hors périmètre de cette spec (rappel)

- Protocole détaillé (schéma JSON complet, versioning) → [spec_protocole.md](spec_protocole.md).
- Lobby, rooms, comptes → [spec_protocole.md](spec_protocole.md).
- Persistance (SQLite, comptes, jetons, réinitialisation) → [spec_persistance.md](spec_persistance.md) ; historique et statistiques hors v1.
- Bots/IA, spectateurs, replays.
- Règles maison : flags `RulesConfig`, définis au fil du développement — état courant dans [spec_protocole.md](spec_protocole.md) §6.4.
