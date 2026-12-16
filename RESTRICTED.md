# Utiliser la version contrôlée de proton-cli

Ce programme communautaire communique avec Proton depuis un terminal. Il déchiffre les données sur la machine. Une personne qui peut lire l'écran, les fichiers de session ou les résultats d'une commande peut donc voir des informations privées.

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

## Ce que protège cette version

- Les commandes Pass restent présentes. La connexion par QR ne propose aucun mot de passe Pass. Si le [mot de passe supplémentaire](https://proton.me/support/pass-extra-password) est activé, laisser la demande sans réponse pour garder le coffre verrouillé. Une saisie réussie [donne accès à Pass pendant la session](docs/pass/README.md#an-extra-password). Une session déjà déverrouillée peut donc être réutilisée par un autre processus du même compte.
- Les commandes d'administration du compte, son export complet, les requêtes libres vers l'API et la mise à jour intégrée sont absents. Seuls `get`, `login` et `logout` sont proposés dans `account`. Le filtre réseau vérifie les destinations des requêtes de session, redirections comprises. Les blocs de fichiers Drive ont leur propre transport et leurs propres jetons.
- Une écriture, un téléchargement ou un export demande une confirmation explicite. Lire une réponse à une invitation dans Mail ne modifie pas l'agenda. Les journaux de diagnostic, le cache des identifiants abrégés et la recherche de mises à jour sont désactivés.
- Ces limites concernent cet exécutable. Elles ne réduisent pas les droits de la session sur les serveurs de Proton. Un programme qui peut lire cette session ou remplacer le binaire reste à considérer comme digne de confiance.

## Compiler depuis la branche stable

Depuis la racine du dépôt, avec la version de Go indiquée dans [go.mod](go.mod) et l'outil [just](https://just.systems/) installé, exécuter les contrôles hors ligne puis compiler.

```sh
just test-fast
CGO_ENABLED=0 go test -tags=restricted ./internal/... ./scripts/... ./cmd/...
CGO_ENABLED=0 go build -tags=restricted -buildvcs=false -trimpath -o proton ./cmd/proton
./proton --version
```

Le paramètre `-tags=restricted` choisit cette variante à la compilation. La compilation ordinaire conserve le catalogue du projet d'origine. Ne pas lancer `just test` ou `go test ./...` pour une vérification hors ligne. Ces commandes incluent des essais sur des comptes réels.
