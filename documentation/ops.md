# Spec — Exploitation (ops) skulldo

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Périmètre :** déploiement VPS, Docker Compose, reverse proxy Caddy existant, observabilité via SigNoz existant, sauvegardes SQLite locales, CI/CD, configuration/secrets, runbooks.
> **Références :** [spec_archi.md](spec_archi.md) · [spec_protocole.md](spec_protocole.md) · [spec_session.md](spec_session.md) · [spec_persistance.md](spec_persistance.md) · [spec_tests.md](spec_tests.md)

**Décisions structurantes actées :**

- **VPS Linux existant**, avec **Caddy déjà en place** (TLS/ACME) et une **stack SigNoz déjà en place**.
- Serveur déployé via **Docker Compose**, **mono-instance**, avec **SQLite** sur volume/bind mount persistant.
- Observabilité : **logs JSON sur stdout**, **`/metrics` Prometheus**, **`/healthz` et `/readyz`** sur un port d'administration local ; collecte par la stack SigNoz/OTel Collector existante, rien de lourd à déployer côté skulldo.
- Sauvegardes : **snapshots SQLite locaux** avec rétention ; **pas de copie hors site en v1** (risque accepté).
- CI : **GitHub Actions** (tests, lint, fuzz, build, image GHCR) ; **déploiement manuel** documenté.
- Pas de zéro-downtime : un redémarrage détruit les rooms/parties en mémoire (`spec_session.md`), les comptes persistent.

---

## 1. Architecture de déploiement

```text
Internet
   │  wss://skulldo.example.com/ws  (TLS géré par Caddy)
   ▼
Caddy (déjà sur le VPS) ──▶ 127.0.0.1:8080  skulldo-server (conteneur Docker)
                                  │
                                  ├── /data/skulldo.db        (bind mount persistant)
                                  └── 127.0.0.1:9090          (administration 9090 : /healthz, /readyz, /metrics)
                                         ▲
SigNoz / OTel Collector (déjà sur le VPS) ─┘ scrape metrics + collecte logs stdout JSON
```

### 1.1 Emplacement sur le VPS

```text
/opt/skulldo/
  compose.yaml
  .env                 # secrets, permissions 0600
  data/                # permissions 0700 ; contient skulldo.db (0600)
  backups/             # permissions 0700 ; snapshots SQLite
  scripts/backup.sh    # script de sauvegarde
```

- Utilisateur de déploiement dédié (ex. `deploy` ou `skulldo`), sans privilèges inutiles ; accès Docker limité.
- Le dossier `data/` et `backups/` doivent appartenir à l'UID utilisé par le conteneur.

### 1.2 Réseau et ports

| Port | Écoute | Exposition | Usage |
|---|---|---|---|
| `8080` | conteneur `0.0.0.0:8080` | publié sur `127.0.0.1:8080` uniquement | WebSocket `/ws` (et uniquement `/ws`) |
| `9090` | conteneur `0.0.0.0:9090` | publié sur `127.0.0.1:9090` uniquement | administration (9090) : `/healthz`, `/readyz`, `/metrics`, `/version` |

- **Ne jamais publier `0.0.0.0:8080` ou `0.0.0.0:9090`** : Docker contourne souvent UFW sur les ports publiés en `0.0.0.0`. Bind explicite sur `127.0.0.1`.
- Pare-feu : autoriser uniquement `80/443` (Caddy), SSH restreint ; le port d'administration (9090) n'est jamais exposé publiquement.
- Si Caddy tourne dans Docker, le serveur peut être joint par le réseau Docker interne (`skulldo-server:8080`) ; dans ce cas ne publier aucun port public, et garder le port d'administration accessible uniquement depuis le réseau interne/hôte.

### 1.3 Caddy (existant)

Ajouter un site dédié dans la configuration Caddy existante :

```caddyfile
skulldo.example.com {
    @ws path /ws
    handle @ws {
        reverse_proxy 127.0.0.1:8080
    }
    respond 404
}
```

- Caddy gère automatiquement TLS (ACME) et l'upgrade WebSocket.
- Seul `/ws` est exposé publiquement ; `/healthz`, `/readyz` et `/metrics` restent sur `127.0.0.1:9090`.
- Le client Godot utilise `wss://skulldo.example.com/ws` (`spec_client_godot.md` §7).
- Si le serveur tourne sur un réseau Docker partagé avec Caddy, remplacer `127.0.0.1:8080` par le nom du service/conteneur (`skulldo-server:8080`).

### 1.4 Conteneur et `compose.yaml`

Exigences de l'image :

- build multi-stage, binaire Go statique (`CGO_ENABLED=0`, driver SQLite pur Go), image finale minimale ;
- exécution en **utilisateur non-root** ;
- point d'entrée unique `skulldo-server`, arrêt propre sur `SIGTERM` (délai `graceful_shutdown_timeout_ms`, défaut 5 s) ;
- volume `/data` pour SQLite ; aucun secret dans l'image ;
- ports `8080` et `9090` exposés ; métadonnées de build (`version`, `commit`) injectées via `-ldflags`.

Exemple de `compose.yaml` :

```yaml
services:
  skulldo:
    image: ghcr.io/<org>/skulldo-server:${SKULLDO_IMAGE_TAG}
    restart: unless-stopped
    env_file: .env
    volumes:
      - ./data:/data
    ports:
      - "127.0.0.1:8080:8080"
      - "127.0.0.1:9090:9090"
    stop_grace_period: 15s
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "5"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:9090/readyz"]
      interval: 15s
      timeout: 3s
      retries: 5
```

- Adapter la commande `healthcheck` à l'image de base (client HTTP minimal présent, ou sous-commande dédiée du binaire si l'image est distroless).
- `stop_grace_period` doit rester supérieur au timeout d'arrêt propre du serveur (5 s par défaut).

### 1.5 Endpoints HTTP

| Endpoint | Port | Réponse |
|---|---|---|
| `/ws` | `8080` | WebSocket uniquement (`spec_protocole.md`) ; toute autre méthode/chemin → `404` |
| `/healthz` | `9090` | Liveness : `200` si le processus répond |
| `/readyz` | `9090` | Readiness : `200` si la base SQLite est accessible et les migrations appliquées, `503` sinon ; SMTP non bloquant |
| `/metrics` | `9090` | Exposition Prometheus texte (voir §3.3) |
| `/version` | `9090` | Version et commit de build (JSON) |

- `/readyz` ne teste pas SMTP : une panne SMTP ne doit pas retirer le serveur du trafic de jeu ; elle est surveillée via logs/métriques.
- Aucun endpoint d'administration n'est proxifié par Caddy.

---

## 2. Configuration et secrets

### 2.1 Convention

- Variables d'environnement préfixées `SKULLDO_`, en `UPPER_SNAKE_CASE`.
- `.env` sur le VPS (`/opt/skulldo/.env`), permissions `0600`, jamais commité.
- `.env.example` dans le dépôt avec des valeurs vides/placeholders, sans secret.
- Le serveur valide la configuration au démarrage et **échoue vite** (code de sortie non nul, log JSON) en cas de valeur invalide ou de secret manquant.

### 2.2 Variables principales

> **Adresses d'écoute — développement vs production :** `.env.example` fournit des valeurs de **développement local** (`127.0.0.1:8080`, `127.0.0.1:9090`, `./data/skulldo.db`). En production Docker Compose, le `.env` du VPS **doit** utiliser les adresses d'écoute du conteneur : `SKULLDO_LISTEN_ADDR=0.0.0.0:8080`, `SKULLDO_ADMIN_ADDR=0.0.0.0:9090`, `SKULLDO_DB_PATH=/data/skulldo.db`. Ce sont les ports publiés par `compose.yaml` sur `127.0.0.1` côté hôte qui assurent la restriction d'accès ; un bind `127.0.0.1` dans le conteneur rendrait `/ws` et l'admin injoignables depuis Caddy/SigNoz.

| Variable | Défaut | Rôle / référence |
|---|---|---|
| `SKULLDO_LISTEN_ADDR` | `0.0.0.0:8080` | Écoute WebSocket (dans le conteneur ; hôte publié sur loopback) |
| `SKULLDO_ADMIN_ADDR` | `0.0.0.0:9090` | Écoute du port d'administration (dans le conteneur ; hôte publié sur loopback) |
| `SKULLDO_DB_PATH` | `/data/skulldo.db` | Base SQLite (`spec_persistance.md`) |
| `SKULLDO_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `SKULLDO_DISCONNECT_GRACE_MS` | `60000` | Délai de grâce (`spec_session.md` §3.2) |
| `SKULLDO_ROOM_IDLE_TTL_MS` | `1800000` | TTL de room (`spec_session.md` §2.1) |
| `SKULLDO_MAX_ROOMS` | `500` | Limite de rooms (`spec_session.md` §7) |
| `SKULLDO_MESSAGE_RATE_LIMIT` | `20/s burst 40` | Limite par connexion (`spec_session.md` §7) |
| `SKULLDO_AUTH_RATE_LIMIT` | `5/min` | Échecs d'auth et demandes de reset (`spec_session.md` §7) |
| `SKULLDO_HEARTBEAT_INTERVAL_MS` | `20000` | Ping applicatif (`spec_protocole.md` §2.3) |
| `SKULLDO_HEARTBEAT_TIMEOUT_MS` | `60000` | Inactivité maximale (`spec_protocole.md` §2.3) |
| `SKULLDO_MAX_MESSAGE_BYTES` | `16384` | Taille max d'un message (`spec_protocole.md` §2.1) |
| `SKULLDO_GRACEFUL_SHUTDOWN_TIMEOUT_MS` | `5000` | Drain à l'arrêt (`spec_session.md` §6.1) |
| `SKULLDO_SESSION_TTL_MS` | `2592000000` (30 j) | Jeton de session glissant (`spec_persistance.md`) |
| `SKULLDO_PASSWORD_RESET_TTL_MS` | `3600000` (1 h) | Jeton de réinitialisation (`spec_persistance.md`) |
| `SKULLDO_ARGON2_MEMORY_KIB` | `65536` | Argon2id (`spec_persistance.md`) |
| `SKULLDO_ARGON2_ITERATIONS` | `3` | Argon2id |
| `SKULLDO_ARGON2_PARALLELISM` | `2` | Argon2id |
| `SKULLDO_SMTP_HOST` | — | Hôte SMTP (`spec_persistance.md` §6.2) |
| `SKULLDO_SMTP_PORT` | `587` | Port SMTP |
| `SKULLDO_SMTP_TLS_MODE` | `starttls` | `starttls`, `tls` (prod) ou `none` (dev uniquement) |
| `SKULLDO_SMTP_USERNAME` / `SKULLDO_SMTP_PASSWORD` | — | Identifiants SMTP (secret) |
| `SKULLDO_SMTP_FROM` | — | Expéditeur (ex. `skulldo <no-reply@example.com>`) |
| `SKULLDO_SMTP_TIMEOUT_MS` | `10000` | Timeout SMTP |
| `SKULLDO_PUBLIC_RESET_URL` | *(vide)* | Base d'un lien de reset dans l'email (optionnel) |
| `SKULLDO_IMAGE_TAG` | — | Tag d'image utilisé par `compose.yaml` (déploiement/rollback) |

### 2.3 SMTP de production

- Utiliser le relais SMTP **LWS** existant, avec les paramètres fournis par LWS : `SKULLDO_SMTP_HOST`, `SKULLDO_SMTP_PORT`, et `SKULLDO_SMTP_TLS_MODE` (`starttls` sur 587 ou `tls` sur 465 selon l'offre LWS).
- Utiliser un mot de passe SMTP **dédié à l'application** (différent du mot de passe de la boîte personnelle) ; le renseigner dans `SKULLDO_SMTP_USERNAME` / `SKULLDO_SMTP_PASSWORD`.
- Configurer **SPF, DKIM et DMARC** sur le domaine d'envoi avec les valeurs fournies dans le panneau LWS, pour la délivrabilité des emails de réinitialisation.
- `SKULLDO_SMTP_PASSWORD` et identifiants sont des secrets : `.env` en `0600`, jamais dans les logs, jamais dans l'image.
- En cas de panne SMTP : les demandes de reset répondent toujours `password_reset_requested` (générique), l'erreur est loguée et comptée en métrique ; aucun crash.

### 2.4 Permissions

- `/opt/skulldo/.env` : `0600`, propriétaire du compte de déploiement.
- `/opt/skulldo/data` : `0700`, `skulldo.db` : `0600` (cf. `spec_persistance.md` §2.1).
- `/opt/skulldo/backups` : `0700`, snapshots `0600`.
- Le conteneur tourne avec un UID non-root dédié ; le bind mount doit être aligné (ou utiliser un volume nommé correctement chowné).

---

## 3. Observabilité (stack SigNoz existante)

### 3.1 Principes

- Le serveur produit uniquement :
  - des **logs JSON sur stdout** ;
  - des **métriques Prometheus** sur `/metrics` (port d'administration local 9090) ;
  - des **healthchecks** `/healthz` et `/readyz`.
- La **stack SigNoz existante** (OTel Collector / ingestion SigNoz) collecte logs et métriques ; skulldo ne déploie ni Prometheus, ni Grafana, ni Loki, ni collecteur supplémentaire.
- Les traces OTLP sont **hors v1** (possibles plus tard sans changement de protocole ; voir §9).

### 3.2 Logs

- Un objet JSON par ligne sur **stdout**, encodé UTF-8 :

```json
{
  "ts": "2026-12-23T12:00:00.123Z",
  "level": "info",
  "service": "skulldo-server",
  "version": "0.1.0",
  "component": "room",
  "msg": "action accepted",
  "room_code": "K7M2QX",
  "action": "StartChallenge",
  "duration_ms": 2
}
```

- Champs recommandés : `ts` (RFC3339 UTC), `level`, `service`, `version`, `component` (`ws`, `protocol`, `session`, `engine`, `store`, `mail`), `msg`, `error_code`, `duration_ms`, `conn_id`, `room_code`.
- **Interdits dans les logs** : mots de passe, jetons (session/reset), contenu des emails de réinitialisation, identifiants SMTP, contenu des mains/piles, nature d'un disque défaussé (`DiscDiscarded.disc`), secrets d'environnement.
- Rotation : le driver Docker `json-file` est borné (`max-size: 10m`, `max-file: 5`) ; la rétention longue est gérée par SigNoz.
- Collecte SigNoz : brancher le pipeline existant sur les logs stdout du conteneur `skulldo-server` (collecte Docker/SigNoz ou receiver `filelog` de l'OTel Collector sur les logs `json-file` du conteneur, en extrayant le champ `log` puis en le parsant comme JSON). Filtrer sur le conteneur `skulldo-server` pour éviter d'ingérer tous les logs de l'hôte.

### 3.3 Métriques

- Endpoint `/metrics` au format Prometheus texte, sur `127.0.0.1:9090`.
- Scraping par l'OTel Collector/SigNoz existant (receiver Prometheus) toutes les 15 s ; exemple de cible : `127.0.0.1:9090`.
- **Topologie Docker :** si l'OTel Collector/SigNoz tourne dans un conteneur, `127.0.0.1:9090` désigne ce conteneur, pas l'hôte : utiliser le réseau Docker partagé (cible `skulldo-server:9090`), le mode `host` du collecteur, ou l'IP de l'hôte. Ne jamais exposer 9090 publiquement.
- **Choix v1 :** `/metrics` est conservé et scrapé par SigNoz ; aucun serveur Prometheus/Grafana dédié n'est déployé. Alternative future : export OTLP direct via le SDK OpenTelemetry Go (sans `/metrics`), hors v1.
- Préfixe `skulldo_` ; métriques minimales :

| Métrique | Type | Labels | Sémantique |
|---|---|---|---|
| `skulldo_build_info` | gauge | `version`, `commit` | Info de build (valeur 1) |
| `skulldo_ws_connections_active` | gauge | — | Connexions WebSocket ouvertes |
| `skulldo_ws_messages_total` | counter | `direction` (`in`/`out`), `type` | Messages WS traités/émis |
| `skulldo_rooms_active` | gauge | `state` (`LOBBY`/`IN_GAME`) | Rooms actives |
| `skulldo_players_connected` | gauge | — | Joueurs connectés |
| `skulldo_actions_total` | counter | `action`, `result` (`ok`/`error`) | Actions de jeu traitées |
| `skulldo_action_duration_seconds` | histogram | `action` | Durée de traitement d'une action |
| `skulldo_errors_total` | counter | `code` | Erreurs protocolaires renvoyées |
| `skulldo_auth_attempts_total` | counter | `result` (`ok`/`fail`), `kind` (`login`/`register`/`reset`) | Tentatives d'authentification |
| `skulldo_forfeit_total` | counter | `cause` (`voluntary`/`timeout`) | Forfaits appliqués |
| `skulldo_room_ttl_expired_total` | counter | — | Rooms détruites par TTL |
| `skulldo_smtp_send_total` | counter | `result` (`ok`/`error`) | Emails de réinitialisation |
| `skulldo_db_size_bytes` | gauge | — | Taille du fichier SQLite (ou info système) |

- Les métriques standard Go/process (`go_*`, `process_*`) peuvent être exposées en complément.
- Ne pas mettre de labels à forte cardinalité (pseudo, email, `room_code`, `player_id`) dans les métriques.

### 3.4 Traces (hors v1)

- Non instrumentées en v1. Si besoin plus tard : SDK OpenTelemetry Go, export OTLP vers l'OTel Collector/SigNoz existant (`OTEL_EXPORTER_OTLP_ENDPOINT`), sans impact sur le protocole ni le client.

### 3.5 Dashboards et alertes SigNoz

Dashboards minimaux :

- **Serveur** : up/ready, connexions WS, messages/s, rooms actives, joueurs connectés, latence p50/p95/p99 des actions, erreurs par code.
- **Auth & comptes** : tentatives login/register/reset, échecs, envois SMTP.
- **Cycle de vie** : forfaits (volontaires/timeout), TTL expirés, redémarrages.
- **Ressources** : mémoire/GC Go, CPU, taille DB, espace disque, logs d'erreur.

Alertes minimales :

- `/readyz` en échec > 2 min ou serveur down ;
- taux d'erreurs protocolaires anormal ou pic d'échecs d'authentification ;
- espace disque > 80 % ou croissance anormale de la DB ;
- sauvegarde locale échouée ou dernière sauvegarde > 26 h ;
- échecs SMTP répétés ;
- chute anormale des connexions WS (redémarrage/coupure).

- Canaux de notification : ceux déjà configurés dans SigNoz (email, Slack, etc.).
- Rétention des logs/métriques : politique de la stack SigNoz existante (à vérifier, ex. 15–30 jours).

---

## 4. Sauvegardes SQLite (locales)

### 4.1 Risque accepté

- **Pas de copie hors site en v1** : une perte du VPS ou du disque entraîne la perte des comptes et jetons. C'est un risque accepté explicitement ; une sauvegarde chiffrée hors site (restic/S3) est recommandée comme évolution (§9).
- Les rooms et parties ne sont pas sauvegardées (mémoire, `spec_session.md` §1.3) : seul SQLite (comptes, jetons, jetons de reset) est concerné.

### 4.2 Stratégie

- Snapshot **quotidien à 03:30 UTC** via l'API de backup SQLite ou `sqlite3 ... ".backup ..."` (compatible WAL), dans `/opt/skulldo/backups/`. Exemple de cron :
  ```cron
  30 3 * * * /opt/skulldo/scripts/backup.sh
  ```
- **Snapshot obligatoire avant chaque déploiement/migration**.
- Rétention : **7 quotidiens + 4 hebdomadaires** (configurable) ; suppression des snapshots plus anciens.
- Vérification d'intégrité après chaque snapshot (`PRAGMA integrity_check`).
- Permissions `0600`, dossier `0700`.

Exemple de script (`scripts/backup.sh`) :

```bash
#!/usr/bin/env bash
set -euo pipefail

DB="/opt/skulldo/data/skulldo.db"
DIR="/opt/skulldo/backups"
STAMP="$(date -u +%Y%m%d-%H%M%S)"
OUT="$DIR/skulldo-$STAMP.db"

mkdir -p "$DIR"
chmod 700 "$DIR"

sqlite3 "$DB" ".backup '$OUT'"
chmod 600 "$OUT"

sqlite3 "$OUT" "PRAGMA integrity_check;" | grep -qx ok

# Rétention : conserver 7 fichiers quotidiens et 4 hebdomadaires (à adapter)
find "$DIR" -name 'skulldo-*.db' -type f -mtime +30 -delete
```

- Exécuter via `cron` ou un timer `systemd` sur l'hôte ; l'échec doit être visible (code de sortie non nul, log, alerte SigNoz ou supervision).
- Si `sqlite3` n'est pas disponible sur l'hôte, l'installer (`apt install sqlite3`) ou exécuter le backup dans un conteneur temporaire montant `data/` et `backups/`.

### 4.3 Restauration

1. `docker compose stop skulldo` (arrêt propre, fermeture `1001` des clients).
2. Vérifier l'intégrité du snapshot choisi : `sqlite3 backup.db "PRAGMA integrity_check;"`.
3. Copier le snapshot vers `/opt/skulldo/data/skulldo.db` ; supprimer `skulldo.db-wal` et `skulldo.db-shm` résiduels.
4. Vérifier propriétaire/permissions (`0600`, UID du conteneur).
5. `docker compose up -d skulldo` ; vérifier `/readyz` = `200` ; tester une connexion/login.
6. Conserver l'ancien fichier corrompu à part pour analyse éventuelle.

- Tester une restauration complète au moins une fois par trimestre (sur un répertoire de test) et noter la procédure.

### 4.4 Migrations et sauvegardes

- Les migrations SQLite sont appliquées automatiquement au démarrage (`spec_persistance.md` §8) et ne sont pas réversibles (`down` non prévu).
- Avant toute mise à jour d'image : snapshot SQLite + vérification d'intégrité.
- En cas d'incompatibilité de migration : rollback de l'image **et** restauration du snapshot pré-déploiement.

---

## 5. CI/CD et déploiement

### 5.1 Intégration continue (GitHub Actions)

Déclencheurs : pull requests et push sur la branche principale ; tags de release.

Étapes CI (alignées sur `spec_tests.md` §7) :

- `go vet ./...`, `golangci-lint run` ;
- `go test ./... -race -count=1` ;
- vérification des seuils de couverture par couche ;
- smoke fuzzing (`FuzzEngineActionSequence`, `FuzzProtocolDecode`, 10 s chacun) ;
- build du binaire ;
- build de l'image Docker et push vers **GHCR** (GitHub Container Registry, le registre d'images de GitHub : `ghcr.io/<org>/skulldo-server`) ;
- tags d'image : `sha-<short>` (immuable) et `vX.Y.Z` sur tag de release ; pas de `latest` utilisé en production.

- Le déploiement n'est **pas** automatique : la CI s'arrête au push de l'image.

### 5.2 Déploiement manuel sur le VPS

Préconditions : CI verte, tag d'image disponible, sauvegarde effectuée, fenêtre de faible activité (le redémarrage détruit les rooms en mémoire).

1. Se connecter au VPS (utilisateur de déploiement) et aller dans `/opt/skulldo`.
2. Lancer le snapshot SQLite pré-déploiement (`scripts/backup.sh`) et vérifier son intégrité.
3. Noter le tag d'image actuel (`SKULLDO_IMAGE_TAG`) pour le rollback.
4. Mettre à jour `.env` si la configuration change (nouvelles variables, secrets).
5. Mettre à jour `SKULLDO_IMAGE_TAG` dans `.env`, puis :

```bash
docker compose pull
docker compose up -d
```

6. Vérifier :
   - `curl -fsS http://127.0.0.1:9090/readyz` → `200` ;
   - `docker compose ps` → `healthy` ;
   - logs récents sans erreur ;
   - métriques/logs visibles dans SigNoz ;
   - test WebSocket/login avec un client.
7. En cas d'échec :
   - remettre l'ancien `SKULLDO_IMAGE_TAG`, `docker compose up -d` ;
   - si une migration a modifié la base de façon incompatible, arrêter le service, restaurer le snapshot pré-déploiement, puis redémarrer l'ancienne image.

### 5.3 Impact d'un redémarrage

- Fermeture propre des WebSockets avec `1001` (`spec_session.md` §6.1) ; les clients se reconnectent avec leur jeton (`spec_client_godot.md` §4.4).
- Les **rooms et parties en mémoire sont perdues** ; les comptes et jetons persistent en base. Les joueurs doivent recréer/rejoindre une room.
- Pas de zéro-downtime en v1 : déployer hors des pics d'activité.

### 5.4 Rollback

- Rollback applicatif : changer `SKULLDO_IMAGE_TAG` vers le tag précédent et `docker compose up -d`.
- Rollback de données : restaurer le snapshot pré-déploiement (§4.3) si la migration est incompatible.
- Conserver les **2 dernières images** sur le registre (version courante + version précédente).

---

## 6. Runbooks

### 6.1 Vérifications de routine

- `/readyz` répond `200` ; conteneur `healthy` ; pas d'erreur récente dans SigNoz.
- Dernière sauvegarde présente et intègre ; âge < 26 h.
- Espace disque et taille DB sous contrôle ; rotation des logs Docker active.
- Certificat TLS Caddy valide (renouvellement automatique) ; `/ws` accessible en `wss://`.

### 6.2 Serveur indisponible

1. `docker compose ps` et `docker compose logs --tail=200 skulldo`.
2. Vérifier `/readyz` sur `127.0.0.1:9090` et l'espace disque.
3. Vérifier Caddy (`systemctl status caddy` / logs Caddy) et le DNS.
4. Redémarrer si nécessaire : `docker compose restart skulldo`.
5. Si la base est corrompue : arrêter, restaurer le dernier snapshot intègre (§4.3), redémarrer.

### 6.3 Échecs SMTP / réinitialisation

- Les demandes de reset restent génériques ; vérifier les logs (`component=mail`, `error_code`) et la métrique `skulldo_smtp_send_total`.
- Vérifier la connectivité/identifiants SMTP et le statut de LWS ; rotation = changer le mot de passe SMTP dans le panneau LWS, le reporter dans `.env` (`SKULLDO_SMTP_PASSWORD`), puis `docker compose up -d`.
- Aucun impact sur le jeu ; les joueurs peuvent redemander un email après rétablissement.

### 6.4 Disque plein

- Identifier la cause : logs Docker, backups, croissance DB.
- Purger les anciens backups selon la rétention ; vérifier la rotation Docker ; étendre le disque si nécessaire.
- Ne jamais supprimer `skulldo.db` ou `skulldo.db-wal` sans arrêt propre et sauvegarde.

### 6.5 Incident de sécurité

- Faire tourner les secrets SMTP et identifiants éventuels dans `.env`, redémarrer.
- En cas de fuite de jetons : les réinitialisations de mot de passe révoquent toutes les sessions ; à défaut, invalider les sessions en base selon la procédure SQLite documentée (`UPDATE sessions SET revoked_at = ...`), après sauvegarde.
- Vérifier les accès SigNoz, les logs d'authentification et les accès SSH ; restreindre le pare-feu si nécessaire.
- Les mots de passe ne sont jamais stockés en clair ; les jetons sont hachés en base.

### 6.6 Mise à jour de l'hôte

- Mettre à jour l'OS, Docker, Caddy et la stack SigNoz de manière planifiée ; sauvegarder la base avant.
- Vérifier `chrony`/NTP actif : les jetons, TTL et timers dépendent de l'heure UTC.
- Redémarrer les services par étapes et vérifier `/readyz` + SigNoz.

---

## 7. Première mise en production — checklist

- [ ] DNS `skulldo.example.com` pointe vers le VPS ; ports 80/443 ouverts.
- [ ] Site Caddy ajouté (proxy `/ws` vers `127.0.0.1:8080`, TLS actif).
- [ ] `/opt/skulldo` créé (`compose.yaml`, `.env` en `0600`, `data/` et `backups/` en `0700`).
- [ ] Secrets SMTP et variables `SKULLDO_*` renseignés ; `SKULLDO_IMAGE_TAG` fixé.
- [ ] `.env` de production utilise `SKULLDO_LISTEN_ADDR=0.0.0.0:8080`, `SKULLDO_ADMIN_ADDR=0.0.0.0:9090` et `SKULLDO_DB_PATH=/data/skulldo.db`.
- [ ] Conteneur démarré, `healthy`, `/readyz` = `200`, `/ws` joignable en `wss://`.
- [ ] Logs JSON visibles dans SigNoz ; métriques `skulldo_*` scrapées ; dashboards et alertes créés.
- [ ] Cron/systemd de sauvegarde actif ; premier snapshot intègre ; restauration testée sur un dossier temporaire.
- [ ] Pare-feu vérifié : `8080`/`9090` non accessibles publiquement.
- [ ] Procédure de déploiement et de rollback testée avec un tag d'image.

---

## 8. Sécurité opérationnelle

- **TLS** : terminé par Caddy (existant) ; aucun `ws://` public ; HSTS/redirections HTTPS gérées par Caddy.
- **Ports** : port d'administration (9090) et port de jeu (8080) publiés uniquement sur `127.0.0.1` ; pare-feu minimal (80/443, SSH restreint) ; attention au contournement UFW par Docker.
- **SSH** : clés uniquement, pas de mot de passe, accès restreint ; utilisateur de déploiement dédié.
- **Secrets** : `.env` `0600`, jamais dans Git ni dans l'image ; rotation SMTP ; logs sans secrets.
- **Base** : `0600`, sauvegardes `0600`, pas de sauvegarde hors site en v1 (risque accepté, voir §4.1).
- **SigNoz** : accès restreint à l'équipe ; ne pas exposer l'interface publiquement sans authentification ; rétention adaptée.
- **Dépendances** : `govulncheck` en CI ; images de base et actions GitHub épinglées/mises à jour ; surveillance des CVE Go/Docker/Caddy.
- **Disponibilité** : mono-instance assumée ; pas de bascule automatique ; sauvegarde/restauration documentée.

---

## 9. Hors périmètre et évolutions

- **Sauvegarde hors site chiffrée** (restic/S3/Backblaze, etc.) : recommandée pour la production réelle ; hors v1 (choix « local seulement »).
- **Multi-instance / sticky sessions / PostgreSQL** : hors v1 (`spec_session.md` §7, `spec_persistance.md` §1.3).
- **Zéro-downtime** : impossible sans persister les rooms ou changer l'architecture ; hors v1.
- **Déploiement automatique** (CI → VPS) : hors v1 ; le déploiement est manuel.
- **Traces OTel** vers SigNoz : optionnelles, hors v1 ; l'infrastructure SigNoz existante est prête à les recevoir.
- **Environnement de staging** : optionnel, même `compose.yaml` avec un autre domaine/base ; non requis en v1.
- **Supervision externe / Uptime** : peut être ajoutée via SigNoz ou un service externe ; hors v1.
- **Packaging mobile et publication sur les stores** : relève du client (`spec_client_godot.md`) et d'une spec dédiée.
- **Design/UX, graphismes, sons** : spec ultérieure.
