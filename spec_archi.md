# Spec — Architecture skulldo

> **Statut :** draft v1 — décisions figées, aucune implémentation n'existe encore.
> **Référence règles :** [regles_skull.md](regles_skull.md)
> **Référence moteur :** [spec_moteur.md](spec_moteur.md)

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
| Persistance | **à décider** (spec ultérieure) | Statistiques, comptes, historique — hors scope initial. |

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
  lobby/                # création/rejoinder parties, matchmaking minimal
  view/                 # filtrage par joueur (information cachée §1.4)
```

Règles de dépendance strictes :

- `engine` n'importe **rien** d'autre que la stdlib.
- `session` connaît `engine` et `protocol`, jamais l'inverse.
- `view` est la **seule** couche qui produit ce que voient les clients — le filtrage d'information cachée (§5.5 de la spec moteur) vit ici et nulle part ailleurs.

## 4. Contrat client ↔ serveur (esquisse)

La spec protocole complète reste à écrire (cf. §9 de la spec moteur). L'esquisse :

**Client → serveur** (actions, reprenant le catalogue du §6 de la spec moteur) :

```json
{ "type": "action", "action": "StartChallenge", "args": { "n": 3 } }
```

**Serveur → client** (deux flux) :

```json
{ "type": "view",   "view": { "state": "PLACE_OR_CHALLENGE", "expected": [...], "legal_actions": {...} } }
{ "type": "event",  "event": { "kind": "DiscPlaced", "player": 2 } }
```

- Chaque client reçoit **sa** vue filtrée : sa main, les infos publiques, jamais la main/pile des autres.
- Les événements publics ne révèlent jamais la nature d'un disque caché (invariant §7.10).
- `view` est renvoyée après chaque action ; `event` pour l'animation/feedback.

## 5. Responsabilités du client Godot

- Rendu 2D : tapis, disques, jetons défis, UI.
- Animations et "game feel" pilotées par les événements (pose, révélation, crâne retourné, défausse).
- Reconnexion : l'état complet est dans la `view` — le client peut se reconstruire à tout moment.
- Aucun calcul de règle. Toute la logique de décision vient du serveur.

## 6. Responsabilités hors moteur côté serveur

Ce que la spec moteur exclut explicitement mais que le serveur doit couvrir :

| Sujet | Décision |
|---|---|
| Timeouts / joueur absent | La machine peut attendre indéfiniment (§8.6) — le serveur choisit : pause, forfait, ou élimination. **À spécifier.** |
| Partie sans fin (§8.4) | Le serveur impose une limite de manches ou de temps si `lone_skull_elimination` est off. |
| Lobby / rooms / comptes | Specs dédiées à venir. |
| Règles maison | Passées via `RulesConfig` figée au démarrage de partie (§1.3). |

## 7. Phases de réalisation suggérées

1. **Moteur Go** : implémenter `spec_moteur.md`, tests sur les invariants §7. Aucun réseau.
2. **Protocole + session** : WebSocket, une room = une partie, actions → événements → vues.
3. **Client Godot minimal** : plateau, poser/揭示er, débogage via deux clients.
4. **Juice** : animations, particules, sons.
5. Lobby, persistance, mobile packaging (Capacitor non requis — Godot exporte en natif).

## 8. Hors périmètre (rappel)

- Protocole détaillé (schéma JSON complet, versioning).
- Lobby, comptes, persistance, statistiques.
- Bots/IA, spectateurs, replays.
- Règles maison (flags `RulesConfig` définis au fur et à mesure).
