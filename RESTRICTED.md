# Utiliser la version contrôlée de proton-cli

Ce programme communautaire communique avec Proton depuis un terminal. Il déchiffre les données sur la machine. Une personne qui peut lire l'écran, les fichiers de session ou les résultats d'une commande peut donc voir des informations privées.

[Connexion](#vérifier-sa-version-et-ouvrir-une-session) · [Recherche](#trouver-une-information) · [Agenda](#essayer-une-modification) · [Courrier](#préparer-un-courriel-sans-lenvoyer) · [Contacts, Drive et Meet](#vérifier-les-contacts-les-fichiers-et-les-réunions) · [Sécurité](#ce-que-protège-cette-version) · [Lire le code](#lire-le-code-pour-la-première-fois)

Dans un terminal, lire `proton calendar events list` de gauche à droite. `proton` lance le programme, `calendar` choisit l’agenda, `events` sélectionne les événements et `list` demande la liste. Une option comme `--zone Europe/Paris` précise comment effectuer cette action.

## Vérifier sa version et ouvrir une session

```sh
proton --version
proton account login --qr
proton account get
```

La première ligne doit afficher `(restricted)`. Si cette mention manque, vérifier quel programme est lancé avec `command -v proton` avant de se connecter. Les versions proposées dans le reste du [README](README.md) sont celles du projet d'origine.

Pour la deuxième ligne, ouvrir un terminal privé, scanner le code dans l'application Proton et vérifier le compte et l'appareil avant d'accepter. Ne jamais transmettre le code. Refaire la connexion sur chaque machine. La troisième ligne affiche le compte actif.

Sous Linux, les sessions de cette version se trouvent dans `~/.config/proton-cli-restricted/` ou sous `$XDG_CONFIG_HOME` si ce réglage existe. Garder ce dossier privé, hors de Git et des dossiers synchronisés. Pour révoquer la session courante, utiliser `proton account logout --yes`. Effacer les fichiers locaux ne suffit pas à révoquer une session chez Proton.

## Trouver une information

| Besoin | À saisir |
| --- | --- |
| Voir les agendas | `proton calendar settings calendars list` |
| Voir les 30 prochains jours | `proton calendar events list --zone Europe/Paris` |
| Chercher une fiche | `proton contacts list --keyword Martin` |
| Lire une fiche précise | `proton contacts get camille@example.org` |
| Voir les cinq derniers messages de la boîte de réception | `proton mail messages list --folder inbox --limit 5` |
| Voir les fichiers à la racine | `proton drive items list /` |
| Voir les réunions | `proton meet meetings list` |
| Voir les index de recherche locaux | `proton index list` |

Ajouter `--help` à chaque niveau pour voir ses options. Par exemple, `proton calendar events update --help` décrit les modifications possibles. L'aide intégrée reste en anglais.

Pour un script, ajouter `--output json --no-input`. Le premier réglage fournit une réponse structurée, le second évite une attente au clavier. Vérifier le code de sortie et les avertissements avant d'utiliser les résultats. Un résultat vide et une erreur de lecture sont deux situations différentes.

## Essayer une modification

```sh
proton calendar events create --title "Atelier" --start 2027-01-11T14:00 \
  --duration 1h30m --zone Europe/Paris --rrule 'FREQ=WEEKLY;COUNT=4' --dry-run
```

Cet exemple prépare quatre lundis de 14 h à 15 h 30. Les guillemets autour de la règle gardent le point-virgule dans le même argument. Vérifier l'agenda, les horaires et les destinataires. Remplacer `--dry-run` par `--yes` uniquement pour appliquer la modification. Les deux options sont incompatibles. Un aperçu peut consulter Proton. Il ne garantit pas que le serveur acceptera l'écriture.

Une **référence** est l'identifiant affiché par le programme. Copier celle de la ligne voulue. Quand deux événements portent le même nom, leur référence permet de les distinguer.

| Portée | Référence à utiliser |
| --- | --- |
| Une seule séance | `AGENDA/EVENEMENT@2027-01-18T14:00` |
| Cette séance et les suivantes | La même référence avec l'option `--onwards` |
| Toute la série | `AGENDA/EVENEMENT`, sans la partie qui commence par `@` |

Les mots en majuscules sont des exemples à remplacer par les vrais identifiants. Après modification, relire la période avec `events list` avant toute nouvelle écriture. Si une requête a été interrompue, commencer par cette vérification pour éviter un doublon.

### Déplacer une séance, garder les autres

Imaginons l’atelier des 11, 18 et 25 janvier et du 1er février. Le 18, il commence à 15 h. Le 25, il est annulé. En février, toutes les séances passent à une heure. Commencer par vérifier ce qui existe et copier les références complètes avec `--full-ids`. Les deux dates de recherche sont incluses.

```sh
proton calendar events list --after 2027-01-11 --before 2027-02-01 --zone Europe/Paris --full-ids --limit 0
proton calendar events update --start 2027-01-18T15:00 --zone Europe/Paris --dry-run -- 'AGENDA/EVENEMENT@2027-01-18T14:00'
proton calendar events delete --dry-run -- 'AGENDA/EVENEMENT@2027-01-25T14:00'
proton calendar events update --onwards --duration 1h --dry-run -o json -- 'AGENDA/EVENEMENT@2027-02-01T14:00'
```

Le double tiret `--` termine les options. Il évite de confondre un identifiant avec une option. Les trois simulations sont indépendantes. Pour réaliser les changements, les appliquer **un par un**, relire le résultat et reprendre les références renvoyées à chaque étape.

- **Une séance** garde la date et l’heure d’origine comme repère, même après déplacement. Une annulation saute la date. La série de quatre créneaux donne alors trois séances, sans report supplémentaire.
- **À partir de cette séance**, `--onwards` coupe la série en deux. Pour agir dès la première, sélectionner la série entière. Une coupure conserve la limite héritée. Donner explicitement `--rrule 'FREQ=WEEKLY;COUNT=4'` fait repartir le décompte à quatre. La nouvelle partie a sa propre référence. La retrouver dans `ids` puis vérifier les deux périodes.
- **Toute la série** peut avoir des exceptions. Si l’aperçu indique `removed_exceptions`, certaines dates deviendraient incompatibles. Arrêter et vérifier chaque date avant de continuer. Tester les scissions complexes sur un agenda sans invités. La conservation des exceptions déplacées lors d’une scission a été testée sur un serveur simulé.
- Une saison scolaire peut se décrire par une répétition hebdomadaire et des séances exclues pendant les vacances. `INTERVAL=2` signifie une semaine sur deux. Vérifier les jours fériés, le fuseau et les passages à l’heure d’été ou d’hiver. Une heure locale peut manquer ou exister deux fois. Dans ce cas, préciser l’heure avec son décalage, par exemple `2027-10-31T02:30:00+01:00`.

### Préparer un courriel sans l’envoyer

```sh
proton mail messages list --folder inbox --keyword réunion --limit 10 -o json --no-input
printf '%s\n' 'Bonjour, la séance est confirmée.' | proton mail drafts create --to camille@example.org --subject 'Atelier' --body - --dry-run -o json --no-input
```

La barre verticale transmet le texte de gauche à la commande de droite. Le tiret après `--body` lui demande de lire cette entrée. Pour du courrier privé, préférer `--body - < message.txt` avec un fichier protégé afin de garder le texte hors de l’historique du terminal. Après vérification, remplacer `--dry-run` par `--yes` sur **cette commande de brouillon** enregistre un brouillon. L’envoi est une opération distincte.

L’aperçu indique l’expéditeur s’il est connu (`from`), les destinataires (`to`), les copies (`cc`), les copies cachées (`bcc`), le nombre de pièces jointes (`attachments`) et, pour un envoi différé, l’heure (`delivery_time`). Contrôler le contenu et les fichiers à part. Garder cet aperçu privé. Avec `reply --everyone`, vérifier les alias et toutes les adresses. **Après une coupure pendant l’envoi**, regarder d’abord les dossiers Envoyés, Planifiés et Brouillons. Relancer la commande pourrait envoyer un deuxième exemplaire.

### Vérifier les contacts, les fichiers et les réunions

| Opération | Exemple de simulation | À vérifier |
| --- | --- | --- |
| Créer une fiche | `proton contacts create --name 'Camille' --email camille@example.org --dry-run` | Chercher les homonymes et les adresses déjà inscrites. |
| Examiner les doublons | `proton contacts merge --dry-run` | La recherche porte sur **tout le carnet**. Deux personnes peuvent partager une adresse. |
| Télécharger dans le dossier courant | `proton drive items download /Documents/atelier.pdf --dest-dir . --dry-run` | Le point représente le dossier courant. Vérifier où il se trouve avec `pwd`. |
| Préparer une visioconférence | `proton meet meetings create --title Atelier --start 2027-01-11T14:00 --duration 1h30m --zone Europe/Paris --dry-run` | Un événement existant peut déjà avoir un lien privé. |

**Contacts.** Une fusion garde la première fiche du groupe. Pour les champs à valeur unique, la première valeur renseignée l’emporte. Les groupes sont associés aux adresses. Avant une fusion globale, prévoir une copie privée au format vCard et relever les groupes. Une fiche peut déjà avoir changé quand une autre échoue. Relire les fiches avant toute reprise.

**Drive.** Une simulation ne télécharge pas le contenu. Les fichiers réellement téléchargés sont déchiffrés. Utiliser un dossier personnel vide et vérifier les noms après un téléchargement groupé. Éviter `--force` si un fichier à conserver existe déjà. Un lien de partage peut donner accès au fichier à quiconque le reçoit.

**Meet.** Pour ajouter un lien depuis l’agenda, voir `proton calendar events create --help` et son option `--meet`. Vérifier les invités avant de créer ou de modifier une réunion. L’option `--no-meet` peut aussi supprimer la réunion associée.

### Comprendre la recherche locale

Un **index** est une copie chiffrée sur cet ordinateur qui accélère les recherches. `proton index list` affiche sa couverture. Sans index Mail, une recherche par mot-clé ne parcourt pas le texte de tous les messages. Vérifier les messages eux-mêmes avant de conclure qu’un texte est absent.

1. Estimer la taille du travail avec `proton index create mail --dry-run`. Le nombre annoncé compte des éléments, pas des octets.
2. Si la copie locale est souhaitée, utiliser `proton index create mail --yes`. La première lecture peut être longue. La même commande peut reprendre une construction interrompue.
3. Une recherche peut mettre à jour un index existant. Si une autre opération tient le verrou ou si la mise à jour échoue, les résultats peuvent dater de la dernière synchronisation. Pour une décision importante, vérifier l’élément directement chez Proton.
4. `proton index watch --yes` entretient les index existants jusqu’à l’arrêt par Ctrl+C. `--dry-run` donne un aperçu sans lancer la surveillance. Avant de supprimer un index, arrêter la surveillance et consulter `proton index delete --dry-run mail`.

Un fichier de verrouillage vide peut rester sur disque après une suppression. Le système gère le verrou pendant l’exécution. Laisser ce fichier à sa place. Si une clé d’index manque, conserver les fichiers ensemble et restaurer la clé correspondante ou reconstruire la copie à partir du compte.

## Ce que protège cette version

- Les commandes Pass restent présentes. La connexion par QR ne propose aucun mot de passe Pass. Si le [mot de passe supplémentaire](https://proton.me/support/pass-extra-password) est activé, annuler toute demande de ce mot de passe avec Ctrl+C pour garder le coffre verrouillé. Une saisie réussie [donne accès à Pass pendant la session](docs/pass/README.md#an-extra-password). Une session déjà déverrouillée peut donc être réutilisée par un autre processus du même compte.
- Les commandes d'administration du compte, son export complet, les requêtes libres vers l'API et la mise à jour intégrée sont absents. Seuls `get`, `login` et `logout` sont proposés dans `account`. Le filtre réseau vérifie les destinations des requêtes de session, redirections comprises. Les blocs Drive passent par un client HTTPS distinct, sur des hôtes de stockage fournis par Proton, sans le jeton de session de l’API. Le contrôle facultatif de compromission de Pass utilise aussi un client séparé qui envoie un préfixe de six caractères de l’empreinte à `credential-check.protonweb.com`.
- Une écriture, un téléchargement ou un export demande une confirmation explicite. Lire une réponse à une invitation dans Mail ne modifie pas l'agenda. Les journaux de diagnostic, le cache des identifiants abrégés et la recherche de mises à jour sont désactivés.
- Ces limites concernent cet exécutable. Elles ne réduisent pas les droits de la session sur les serveurs de Proton. Un programme qui peut lire cette session ou remplacer le binaire reste à considérer comme digne de confiance.

## Lire le code pour la première fois

Go regroupe les fichiers d’un dossier en **paquet**. `func` annonce une fonction, `type` définit une forme de données et `err` contient l’erreur éventuelle. Dans `if err != nil`, lire « si quelque chose a échoué ». Un fichier terminé par `_test.go` présente des exemples vérifiables. Ces exemples ne sont pas inclus dans le programme installé.

### Suivre un déplacement de séance

Prenons `proton calendar events update --location 'Salle 2' --dry-run -- 'AGENDA/EVENEMENT@2027-01-18T14:00'`. Ouvrir les fichiers dans cet ordre. Pour retrouver une fonction, rechercher son nom dans le fichier.

| Étape | Fichier et point de repère | Question à se poser |
| --- | --- | --- |
| 1 | [main.go](cmd/proton/main.go) appelle `cli.Execute` | Où commence le programme ? |
| 2 | [root.go](internal/cli/root.go), `assembleRoot` et [optional_restricted.go](internal/cli/optional_restricted.go) | Quelles actions sont disponibles dans cet exécutable ? |
| 3 | [restricted.go](internal/cli/restricted.go), `checkRestricted` | Cette action exige-t-elle une confirmation ou un aperçu ? |
| 4 | [app.go](internal/app/app.go), `New` | Comment les services partagent-ils la session et les réglages ? |
| 5 | [events.go de l’interface](internal/cli/calendar/events.go), `resolveEvent` puis `reachOf` | Quelle séance est visée et quels champs changeront ? |
| 6 | [events.go du service](internal/service/calendar/events.go), `EventScope` et [recurrence.go](internal/ical/recurrence.go) | Quelles dates sont concernées ? Les exceptions restent-elles valides ? |
| 7 | [invoke.go](internal/cli/kit/invoke.go), `Mutate` | Avec `--dry-run`, le programme affiche l’aperçu et sort avant d’appliquer la modification. |
| 8 | [sync.go](internal/service/calendar/sync.go) et [batch.go](internal/proton/batch.go) | Avec `--yes`, comment chaque réponse est-elle rattachée à la bonne opération ? |

Trois noms du format calendrier aident à lire les fonctions. `RRULE` décrit la répétition. `EXDATE` retire une date. `RECURRENCE-ID` rattache une séance modifiée à sa place d’origine dans la série. Voir les [exemples de séries et d’exceptions](internal/service/calendar/occurrences_test.go) et les [règles du format iCalendar](https://www.rfc-editor.org/rfc/rfc5545#section-3.8.4.4).

### Retrouver les autres mécanismes

| Sujet | Où regarder |
| --- | --- |
| Session, renouvellement et limites réseau | [Session sur disque](internal/account/session/session.go), [filtre des requêtes](internal/proton/restricted.go), [client HTTP](internal/proton/client.go) |
| Courrier | [Préparation de l’aperçu](internal/cli/mail/compose.go), [envoi](internal/service/mail/send.go), [tests de confirmation](internal/service/mail/drafts_test.go) |
| Contacts | [Fusion des valeurs et vérification des groupes](internal/service/contacts/contacts.go), [tests sur les doublons](internal/service/contacts/contacts_test.go) |
| Fichiers | [Transfert des blocs Drive](internal/service/drive/transfer.go), [écritures locales](internal/localfile/file.go) |
| Visioconférence | [Choix de la réunion](internal/cli/meet/meetings.go), [service Meet](internal/service/meet) |
| Recherche | [Verrou partagé](internal/search/lock.go), [enregistrements chiffrés](internal/search/store.go), [tests de reprise](internal/search/store_test.go) |

Pour corriger un défaut, commencer par un petit test qui reproduit le problème avec des données inventées. Modifier la fonction commune aux opérations concernées. Relancer le test, puis les vérifications ci-dessous. Cette méthode permet de garder une seule implémentation du calcul de récurrence, du contrôle des lots ou du verrouillage.

## Compiler depuis la branche stable

Depuis la racine du dépôt, avec la version de Go indiquée dans [go.mod](go.mod) et l'outil [just](https://just.systems/) installé, exécuter les contrôles hors ligne puis compiler.

```sh
just test-fast
CGO_ENABLED=0 go test -tags=restricted ./internal/... ./scripts/... ./cmd/...
CGO_ENABLED=0 go build -tags=restricted -buildvcs=false -trimpath -o proton ./cmd/proton
./proton --version
```

Le paramètre `-tags=restricted` choisit cette variante à la compilation. La compilation ordinaire conserve le catalogue du projet d'origine. Ne pas lancer `just test` ou `go test ./...` pour une vérification hors ligne. Ces commandes incluent des essais sur des comptes réels.
