# Spec — Persistance skulldo

> **Statut :** draft v1 — décisions v1 actées, aucune implémentation n'existe encore ; points ouverts listés dans les specs.
> **Périmètre :** comptes, mots de passe, jetons de session, jetons de réinitialisation, base SQLite, migrations, envoi SMTP des emails de réinitialisation.
> **Références :** [spec_archi.md](spec_archi.md) · [spec_protocole.md](spec_protocole.md) · [spec_session.md](spec_session.md)

**Décisions structurantes actées :**

- Stockage **SQLite** (fichier local, driver pur Go `modernc.org/sqlite`, pas de cgo).
- Périmètre v1 : **comptes + jetons** uniquement (historique et statistiques plus tard).
- Jetons de session **30 jours glissants**, stockés hachés, prolongés à chaque authentification réussie.
- **Email requis** et unique, **non vérifié en v1** ; il sert à la connexion (pseudo **ou** email) et à la réinitialisation de mot de passe.
- Envoi des emails par **SMTP direct** (pas d'abstraction Mailer dédiée).
- Réinitialisation de mot de passe : jeton à usage unique valable **1 h**, **révoque toutes les sessions** du compte, pas de reconnexion automatique.
- Mots de passe hachés en **Argon2id** (format PHC).
- Migrations SQL **embarquées** (`embed.FS`) appliquées au démarrage.

---

## 1. Principes

### 1.1 Source de vérité

- La base SQLite est la source de vérité pour les **comptes**, les **sessions** et les **jetons de réinitialisation**.
- Les rooms, parties, timers et présence restent en mémoire (`spec_session.md` §1.3) et ne sont pas persistés en v1.
- La couche protocole/session n'accède jamais directement à SQL : elle passe par un dépôt (`store`) typé.

### 1.2 Aucun secret en clair

- Les mots de passe ne sont jamais stockés ni logués : uniquement leur hash Argon2id.
- Les jetons (session et réinitialisation) sont générés aléatoirement côté serveur et **seul leur hash SHA-256** est stocké.
- Les jetons en clair n'apparaissent que dans la réponse réseau ou l'email, jamais dans les logs ni dans les URLs serveur.

### 1.3 Mono-instance

- SQLite implique un seul processus serveur écrivain. Le déploiement v1 est donc **mono-instance** (cohérent avec `spec_session.md` §7).
- Un passage futur à PostgreSQL se ferait derrière le même dépôt, avec les mêmes tables logiques.

---

## 2. SQLite

### 2.1 Fichier et paramètres

| Élément | Valeur |
|---|---|
| Chemin | `db_path`, défaut `./data/skulldo.db` (créer le dossier parent au démarrage) |
| Driver | `modernc.org/sqlite` (pur Go, `database/sql`) |
| Journal | `WAL` |
| Clés étrangères | `foreign_keys = ON` |
| Attente verrou | `busy_timeout = 5000` ms (configurable) |
| Pool | `MaxOpenConns` petit (défaut 4), `MaxIdleConns` 4 |
| Permissions fichier | `0600` (créé avec des permissions restrictives) |

Exemple de DSN :

```text
file:./data/skulldo.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)
```

- Les écritures sont rares (inscriptions, connexions, révocations, réinitialisations) : `busy_timeout` suffit à absorber la contention entre lecteurs et écrivain unique.
- Les requêtes sont toujours **paramétrées** (jamais de concaténation SQL).
- Les sauvegardes relèvent de [ops.md](ops.md) (copie cohérente avec checkpoint WAL ou API de backup SQLite).

### 2.2 Conventions

- Horodatages : entiers **Unix en millisecondes UTC** (`INTEGER`).
- Chaînes : UTF-8 ; pseudos et emails normalisés avant comparaison/insertion.
- Booléens : `INTEGER` `0`/`1` si nécessaire (les schémas v1 n'en ont pas).
- Identifiants internes : `INTEGER PRIMARY KEY AUTOINCREMENT` (non exposés par le protocole).

---

## 3. Schéma

### 3.1 Migration initiale (`0001_init.sql`)

```sql
CREATE TABLE accounts (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT    NOT NULL COLLATE NOCASE UNIQUE
                          CHECK (length(username) BETWEEN 3 AND 24),
    email         TEXT    NOT NULL UNIQUE
                          CHECK (length(email) <= 254),
    password_hash TEXT    NOT NULL,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);

CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id   INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_hash   TEXT    NOT NULL UNIQUE,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL,
    revoked_at   INTEGER
);

CREATE INDEX idx_sessions_account ON sessions(account_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);

CREATE TABLE password_reset_tokens (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_hash TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    used_at    INTEGER,
    revoked_at INTEGER
);

CREATE INDEX idx_reset_account ON password_reset_tokens(account_id);
CREATE INDEX idx_reset_expires ON password_reset_tokens(expires_at);
```

### 3.2 `accounts`

| Colonne | Sémantique |
|---|---|
| `id` | Identifiant interne, jamais exposé par le protocole. |
| `username` | Pseudo affiché ; unicité **insensible à la casse** (`COLLATE NOCASE`, pseudos ASCII `[A-Za-z0-9_-]`). |
| `email` | Email **normalisé en minuscules** avant insertion ; unique. Requis en v1, non vérifié. |
| `password_hash` | Hash Argon2id au format PHC (ex. `$argon2id$v=19$m=65536,t=3,p=2$...`). |
| `created_at` / `updated_at` | Dates de création et de dernière modification (changement de mot de passe). |

- L'email n'est **pas vérifié** en v1 (décision : email informatif, utilisé pour la connexion et la réinitialisation). Aucune colonne `email_verified_at` n'est créée ; une vérification future ferait l'objet d'une migration.
- L'unicité de l'email repose sur la normalisation applicative (`strings.ToLower(strings.TrimSpace(...))`) avant insertion ; une migration future pourra ajouter `COLLATE NOCASE` si nécessaire.

### 3.3 `sessions`

| Colonne | Sémantique |
|---|---|
| `account_id` | Compte propriétaire (`ON DELETE CASCADE`). |
| `token_hash` | SHA-256 hexadécimal du jeton opaque remis au client. |
| `created_at` | Émission du jeton. |
| `last_used_at` | Dernière authentification réussie avec ce jeton. |
| `expires_at` | Date d'expiration glissante (`last_used_at + session_ttl_ms`). |
| `revoked_at` | `NULL` si actif ; date de révocation (`logout`, réinitialisation de mot de passe, révocation serveur). |

- Plusieurs jetons actifs peuvent coexister pour un même compte (plusieurs connexions/appareils) ; le protocole impose qu'une seule connexion WebSocket soit active à la fois par compte (`4002`), pas un seul jeton.
- Un jeton est valide si `revoked_at IS NULL` et `expires_at > now`.

### 3.4 `password_reset_tokens`

| Colonne | Sémantique |
|---|---|
| `account_id` | Compte concerné (`ON DELETE CASCADE`). |
| `token_hash` | SHA-256 hexadécimal du jeton envoyé par email. |
| `created_at` / `expires_at` | Émission et expiration (`created_at + password_reset_ttl_ms`, défaut 1 h). |
| `used_at` | Renseigné à l'utilisation (usage unique). |
| `revoked_at` | Renseigné quand un nouveau jeton est demandé ou après réinitialisation. |

- Un jeton de réinitialisation est valide si `used_at IS NULL`, `revoked_at IS NULL` et `expires_at > now`.

---

## 4. Mots de passe

- Algorithme : **Argon2id** (`golang.org/x/crypto/argon2`), encodé au format PHC.
- Paramètres par défaut (configurables) : mémoire `65536` Kio (64 Mio), itérations `3`, parallélisme `2`, sel aléatoire `16` octets, clé dérivée `32` octets.
- Le sel est généré par `crypto/rand` à chaque hash et inclus dans la chaîne PHC.
- Vérification : parser la chaîne PHC et comparer en temps constant.
- Politique de mot de passe (validée avant hachage, cf. `spec_protocole.md` §4.2) : 8 à 128 caractères.
- Un hash jamais vérifié n'est jamais logué ; les erreurs de vérification ne distinguent pas « compte inconnu » et « mot de passe faux » côté protocole (`INVALID_CREDENTIALS`).
- Si les paramètres Argon2 changent, un rehash silencieux au prochain `login` réussi peut être ajouté (non requis en v1).

---

## 5. Jetons de session

### 5.1 Génération et stockage

- Jeton : `32` octets aléatoires (`crypto/rand`), encodé en `base64url` sans padding (43 caractères).
- Stockage : `hex(SHA-256(jeton))` dans `sessions.token_hash`.
- Le jeton en clair n'est renvoyé qu'une fois, dans le message `session` (`spec_protocole.md` §4.2).
- Le client le stocke dans son stockage sécurisé et le renvoie dans `hello.token`.

### 5.2 Validation et expiration glissante

À chaque `hello` portant un jeton :

1. calculer `hash = hex(SHA-256(jeton))` ;
2. chercher la ligne `sessions` correspondante ;
3. refuser (traiter comme non authentifié, `welcome.account = null`) si absente, `revoked_at` non nul ou `expires_at <= now` ;
4. si valide, dans une transaction :
   - `last_used_at = now` ;
   - `expires_at = now + session_ttl_ms` (défaut 30 jours) ;
5. renvoyer le compte associé dans `welcome`.

- L'expiration est **glissante** : chaque authentification réussie repousse l'échéance de 30 jours.
- Un jeton expiré ou révoqué n'est jamais supprimé immédiatement ; il est simplement refusé (nettoyage périodique ci-dessous).

### 5.3 Révocation

| Événement | Effet |
|---|---|
| `logout` | `revoked_at = now` sur le jeton courant uniquement |
| Réinitialisation de mot de passe réussie | `revoked_at = now` sur **tous** les jetons du compte |
| Révocation serveur / compte bloqué (futur) | `revoked_at = now` sur les jetons concernés |
| Suppression du compte (futur) | `ON DELETE CASCADE` supprime les jetons |

### 5.4 Nettoyage

- Tâche périodique (au démarrage et toutes les heures, par exemple) :
  - supprimer les lignes `sessions` dont `expires_at < now - 7 jours` ou `revoked_at < now - 7 jours` ;
  - supprimer les lignes `password_reset_tokens` dont `expires_at < now - 7 jours` ou `used_at/revoked_at < now - 7 jours`.
- Le nettoyage n'est pas critique pour la correction : un jeton expiré ou révoqué est déjà refusé par la validation.

---

## 6. Email et réinitialisation de mot de passe

### 6.1 Email du compte

- Requis à l'inscription, format validé (`INVALID_EMAIL`), longueur ≤ 254, normalisé en minuscules, unique (`EMAIL_TAKEN`).
- Utilisé comme identifiant de connexion alternatif au pseudo (`login.identifier` accepte pseudo **ou** email, insensible à la casse).
- **Non vérifié en v1** : aucun email de vérification n'est envoyé à l'inscription ; l'email sert à la connexion et à la réinitialisation.
- L'email n'est pas exposé dans les vues de partie (`room.players[]` n'a que `username`) ; il est renvoyé dans l'objet `account` de `welcome`/`session` au propriétaire du compte.

### 6.2 Envoi SMTP

Envoi **SMTP direct** (pas d'interface Mailer dédiée en v1), configuré côté serveur :

| Paramètre | Défaut | Rôle |
|---|---|---|
| `smtp_host` | — | Hôte SMTP |
| `smtp_port` | `587` | Port (`587` STARTTLS, `465` TLS implicite, `1025` Mailpit en dev) |
| `smtp_tls_mode` | `starttls` | `starttls`, `tls` ou `none` (dev local uniquement) |
| `smtp_username` / `smtp_password` | — | Identifiants SMTP si requis |
| `smtp_from` | — | Expéditeur (ex. `skulldo <no-reply@example.com>`) |
| `smtp_timeout_ms` | `10000` | Timeout de connexion/envoi |
| `public_reset_url` | *(vide)* | Si renseigné, base d'un lien `...?token=...` ajouté au corps de l'email |

- En développement : Mailpit ou serveur SMTP local (`smtp_host=localhost`, `smtp_port=1025`, `smtp_tls_mode=none`).
- En tests : faux serveur SMTP local ; aucune dépendance à un service externe.
- En production : TLS obligatoire (`starttls` ou `tls`), identifiants fournis par l'environnement.
- En cas d'échec d'envoi : erreur loguée côté serveur, mais la réponse au client reste générique (§6.3) ; pas de file de retry en v1.

### 6.3 Demande de réinitialisation (`request_password_reset`)

Requête client :

```json
{ "type": "request_password_reset", "email": "alice@example.com" }
```

Traitement serveur :

1. normaliser et valider le format de l'email (`INVALID_EMAIL` si invalide) ;
2. appliquer le rate limiting (`auth_rate_limit`, `RATE_LIMITED`) ;
3. répondre **toujours** `password_reset_requested` (réponse générique, aucune indication sur l'existence du compte) ;
4. si un compte correspond à cet email :
   - révoquer (`revoked_at = now`) tous ses jetons de réinitialisation encore actifs ;
   - générer un jeton aléatoire (32 octets, `base64url`), stocker `hex(SHA-256(jeton))`, `expires_at = now + 1 h` ;
   - envoyer l'email SMTP contenant le jeton (et le lien `public_reset_url?token=...` si configuré), avec mention de la durée de validité et de l'ignorance à donner si la demande n'émane pas du joueur.

- Aucun mot de passe n'est jamais envoyé par email.
- La réponse `password_reset_requested` ne contient ni email ni compte.

### 6.4 Réinitialisation (`reset_password`)

Requête client :

```json
{ "type": "reset_password", "token": "jeton-recopié", "new_password": "nouveau-mot-de-passe" }
```

Traitement serveur, dans une transaction :

1. valider le format de `new_password` (`INVALID_PASSWORD`) ;
2. calculer `hash = hex(SHA-256(token))` et chercher un jeton valide (`used_at IS NULL`, `revoked_at IS NULL`, `expires_at > now`) ;
   - s'il n'existe pas ou n'est plus valide → `INVALID_RESET_TOKEN` ;
3. hacher le nouveau mot de passe (Argon2id) ;
4. `UPDATE accounts SET password_hash = ..., updated_at = now WHERE id = account_id` ;
5. `UPDATE password_reset_tokens SET used_at = now WHERE id = ...` ;
6. révoquer tous les autres jetons de réinitialisation actifs du compte (`revoked_at = now`) ;
7. révoquer **toutes** les sessions du compte (`UPDATE sessions SET revoked_at = now WHERE account_id = ... AND revoked_at IS NULL`) ;
8. répondre `password_reset` (succès) ; **pas de connexion automatique** : le joueur doit appeler `login` avec son nouveau mot de passe ;
9. fermer immédiatement toutes les **autres** connexions WebSocket actives du compte avec le code `4003` (`SESSION_REVOKED`) ; la connexion qui a envoyé `reset_password` reste ouverte ; si elle était authentifiée, son authentification est réinitialisée (le serveur lui envoie `session { account: null }` après `password_reset`) et, si elle était membre d'une room/partie, elle en est détachée et traitée comme une déconnexion normale ([spec_session.md](spec_session.md) §5.6).

- Le jeton de réinitialisation est à **usage unique** et expire au bout de 1 h.
- Une nouvelle demande de réinitialisation invalide les jetons précédents.
- Après succès, tous les appareils connectés avec l'ancien mot de passe sont immédiatement déconnectés (`4003`), sauf la connexion qui a effectué la réinitialisation (qui reste ouverte, éventuellement déconnectée logiquement si elle était authentifiée et détachée de sa room le cas échéant) ; les appareils qui étaient dans une room/partie déclenchent le flux normal de déconnexion/grâce (`spec_session.md` §3).

---

## 7. Transactions et concurrence

### 7.1 Inscription

- Vérifier le format des champs côté protocole (`INVALID_USERNAME`, `INVALID_EMAIL`, `INVALID_PASSWORD`).
- Insérer le compte dans `accounts` et le jeton de session dans `sessions` dans une **même transaction** ; si la contrainte d'unicité échoue :
  - conflit de pseudo → `USERNAME_TAKEN` ;
  - conflit d'email → `EMAIL_TAKEN`.
- Après commit, renvoyer `session` avec le jeton en clair.
- Deux inscriptions concurrentes sur le même pseudo/email : la contrainte `UNIQUE` de SQLite tranche ; le serveur renvoie l'erreur correspondante au perdant.

### 7.2 Connexion

1. Chercher le compte par pseudo **ou** email normalisé (`WHERE username = ? COLLATE NOCASE OR email = ?`, l'email étant passé en minuscules).
2. Vérifier le mot de passe avec Argon2id ; en cas d'échec ou de compte inconnu → `INVALID_CREDENTIALS` (même code, même message).
3. Créer un jeton de session et renvoyer `session`.

### 7.3 Validation de jeton (`hello`)

- Lecture puis mise à jour glissante dans une transaction (`last_used_at`, `expires_at`).
- En cas de jeton invalide/expiré/révoqué : pas d'erreur dédiée, `welcome.account = null` (cf. `spec_protocole.md` §4.1).
- Plusieurs validations concurrentes du même jeton sont idempotentes (même résultat, dernière écriture gagne pour `last_used_at`/`expires_at`).

### 7.4 Réinitialisation

- Toute la partie base de §6.4 (étapes 3 à 7) est dans une seule transaction : soit le mot de passe change et toutes les sessions sont révoquées, soit rien ne change. La réponse réseau et la fermeture des WebSockets (étapes 8-9) ont lieu après le commit.
- Verrouillage SQLite (`busy_timeout`) absorbe la concurrence entre connexions ; un échec `SQLITE_BUSY` résiduel est retourné en `INTERNAL_ERROR` (pas de mutation partielle).

### 7.5 Limites

- SQLite WAL + un seul processus : les lectures sont concurrentes, les écritures sérialisées.
- Aucune écriture dans un handler HTTP/WebSocket sans passer par le dépôt ; pas de transaction longue (pas d'appel SMTP à l'intérieur d'une transaction : l'email est envoyé **après** le commit de la création du jeton de réinitialisation).
- En cas d'échec d'envoi SMTP après commit, le jeton reste en base mais n'a pas été reçu : une nouvelle demande le révoquera.

---

## 8. Migrations

- Migrations SQL embarquées dans le binaire via `embed.FS` (dossier `internal/store/migrations/`).
- Table de suivi :

```sql
CREATE TABLE schema_migrations (
    version    INTEGER PRIMARY KEY,
    applied_at INTEGER NOT NULL
);
```

- Au démarrage : appliquer dans l'ordre croissant les fichiers `0001_init.sql`, `0002_*.sql`… non encore enregistrés, chacun dans une transaction.
- En cas d'échec : arrêter le serveur avec un message explicite (pas de démarrage à moitié migré).
- Pas de migrations « down » en v1 ; les sauvegardes avant migration relèvent de [ops.md](ops.md).
- Toute évolution du schéma (historique, statistiques, vérification d'email, etc.) passe par une nouvelle migration.

---

## 9. Configuration

| Paramètre | Défaut | Rôle |
|---|---|---|
| `db_path` | `./data/skulldo.db` | Fichier SQLite |
| `db_busy_timeout_ms` | `5000` | Attente verrou SQLite |
| `session_ttl_ms` | `2592000000` (30 jours) | Durée de validité glissante d'un jeton de session |
| `password_reset_ttl_ms` | `3600000` (1 h) | Durée de validité d'un jeton de réinitialisation |
| `argon2_memory_kib` | `65536` | Mémoire Argon2id (Kio) |
| `argon2_iterations` | `3` | Itérations Argon2id |
| `argon2_parallelism` | `2` | Parallélisme Argon2id |
| `smtp_host` | — | Hôte SMTP |
| `smtp_port` | `587` | Port SMTP |
| `smtp_tls_mode` | `starttls` | `starttls` / `tls` / `none` (dev uniquement) |
| `smtp_username` / `smtp_password` | — | Identifiants SMTP |
| `smtp_from` | — | Expéditeur |
| `smtp_timeout_ms` | `10000` | Timeout SMTP |
| `public_reset_url` | *(vide)* | Base d'un lien de réinitialisation dans l'email |

- Les paramètres de rate limiting (`auth_rate_limit`, `message_rate_limit`) sont définis dans `spec_session.md` §7.
- Les secrets (`smtp_password`, éventuellement identifiants) sont fournis par l'environnement ou un fichier de secrets, jamais commités dans le dépôt.

---

## 10. Sécurité

- **Mots de passe** : Argon2id avec sel aléatoire ; jamais logués ; erreurs de connexion uniformes (`INVALID_CREDENTIALS`).
- **Jetons** : 256 bits aléatoires ; hash SHA-256 en base ; jamais logués ; jamais dans une URL serveur.
- **Réinitialisation** : réponse générique (pas d'énumération de comptes) ; jeton à usage unique, 1 h ; révocation des jetons précédents et de toutes les sessions ; rate limiting.
- **SMTP** : TLS obligatoire en production (`starttls` ou `tls`), `none` réservé au développement local ; timeout d'envoi ; pas de retry infini.
- **Base** : fichier hors dépôt, permissions `0600`, requêtes paramétrées, `foreign_keys=ON`.
- **Logs** : ne jamais journaliser mots de passe, jetons en clair, contenu des emails de réinitialisation ni identifiants SMTP.
- **Comptes** : pseudo et email uniques ; validation de format avant accès base.
- **Risque accepté v1 — email non vérifié** : un tiers peut enregistrer l'email d'un autre joueur ; la réinitialisation sera alors envoyée à ce tiers. La vérification d'email est hors v1 ; elle est recommandée avant une exposition publique large (migration `email_verified_at`).

---

## 11. Hors périmètre et points ouverts

- **Vérification d'email** : non implémentée en v1 (email informatif, non vérifié) ; migration future possible (`email_verified_at`).
- **Changement d'email / de pseudo** : non prévu en v1.
- **Suppression de compte / RGPD** : hors v1 (les `ON DELETE CASCADE` sont prêts).
- **Historique de parties et statistiques** : hors v1 ; tables dédiées ultérieures.
- **OAuth / autres fournisseurs d'identité** : hors v1.
- **File d'envoi d'emails / retry / outbox** : hors v1 (SMTP direct synchrone).
- **PostgreSQL / multi-instance** : hors v1 ; le dépôt est conçu pour rester remplaçable.
- **Sauvegardes et supervision de la base** : [ops.md](ops.md).
- **Page web de réinitialisation** : hors v1 ; le client Godot saisit le jeton reçu par email (ou le lien `public_reset_url` est utilisé si une page est ajoutée plus tard).
