# Roudix — thème d'icônes natif

Thème autonome fait pour Roudix, en complément de Tela-Roudix et Papirus-Roudix (qui restent inchangés).
Deux variantes : **Roudix** (tuiles sombres) et **Roudix-Light** (tuiles crème).

## Style
Repris des icônes Roudix existantes (`io.roudix.store.svg`) et de `Roudix.json` :
carré arrondi 48×48 (`rx=10`), dégradé chaud, reflet en haut, liseré fin, glyphe orange
(`#ffc878 → #ff8c42` en sombre, `#e0661a → #c98a1e` en clair).

## Comment les icônes d'apps sont produites
1. **Logos de marques** (simple-icons) : recentrés, redimensionnés d'après leur vraie boîte englobante, recolorés en dégradé orange.
   Les wordmarks illisibles en carré (zoom, vmware, kicad) sont remplacés par un glyphe Roudix.
2. **Marques absentes de simple-icons** : redessinées à la main, inspirées des formes de Tela/Papirus
   (VS Code, Slack, Edge, Chromium, Word, Excel, PowerPoint, Outlook, OneNote, Office, Teams, Skype, Messenger, Typora, Remmina).
3. **Toutes les autres apps** (~940 noms) : l'icône d'origine de **Tela** (sinon **Papirus**) est **convertie en style Roudix** :
   les couleurs du SVG sont remappées par luminance sur une rampe brun → orange → crème, puis l'icône est insérée dans la tuile Roudix.
   Chaque app garde sa forme reconnaissable, en palette Roudix, et tout reste vectoriel.
4. Les ~90 noms sans icône source exploitable (noms génériques FreeDesktop) ont un glyphe Lucide dans la tuile.

### Fonds retirés sur les icônes converties
`tools/unplate_imported.py` enlève le disque ou carré de fond hérité de Tela / Papirus (« icône dans l'icône »), agrandit
le glyphe et l'éclaircit. Les cas ambigus ne sont pas touchés ; pour exclure une app, l'ajouter à `SKIP`.
À relancer après `build_roudix.py` (dépendances : lxml, cairosvg, pillow) :

    python3 tools/unplate_imported.py

## Contenu
| Dossier | Contenu |
|---|---|
| `scalable/apps` | ~220 logos de marques + ~700 icônes converties + une quarantaine de glyphes génériques |
| `scalable/categories` | `applications-*`, `preferences-*` |
| `scalable/places` | dossiers Roudix (nu, ouvert, documents, téléchargements, musique, images, vidéos, git…), maison, bureau, corbeille (vide/pleine), réseau, **logo Roudix** en `start-here` / `distributor-logo` |
| `scalable/mimetypes` | pages Roudix avec un glyphe par famille (texte, PDF, image, audio, vidéo, archive, code, tableur, présentation, police, base de données…) |
| `scalable/devices` | disques, clé USB, optique, clavier, souris, manette, imprimante, casque, webcam, batterie, bluetooth… |

**Noms d'icônes** : pris sur Tela (fichiers + alias) ; les alias sont des liens symboliques. `mapping.json` détaille les apps
(`apps_brand`, `apps_imported`, `apps_generic`). Aperçus dans `previews/`.

## Icônes d'interface (actions / tray / statuts)
Pas redessinées : ce sont les jeux **monochromes 16/22/24 px de Papirus-Dark** (Papirus-Light pour la variante claire),
embarqués et **recolorés en orange Roudix** (primaire de `Roudix.json` : `#FF8C42` sombre, `#E0661A` clair ; rouge/vert/orange sémantiques conservés) (`16x16|22x22|24x24/{actions,panel,status}`, déclarés **avant** `scalable/*` dans `index.theme`).
Aux petites tailles (barres d'outils, tray, menus) on a donc `go-previous`, `edit-find`, `audio-volume-*`, engrenage,
écran… ; à 32 px et plus, les tuiles Roudix. Sans ça, si le thème parent ne fournit pas le nom, KDE/Qt le tronque
(`go-previous` → `go`) et tombe sur une icône d'app en tuile (gopher Go, haut-parleur Tela…).
Pour régénérer : `python3 tools/add_papirus_ui.py <dépôt papirus-icon-theme>`.

## Icônes symboliques (tray, menus, popups Plasma)
Les `*-symbolic` de **Papirus-Dark / Papirus-Light** (16/22/24 px, tous contextes : `actions, apps, categories, devices,
emblems, mimetypes, places, status`) sont embarquées dans `{16x16,22x22,24x24}/symbolic/*` et **recolorées en orange Roudix**
(texte `#dfdfdf`/`#444444` et bleu highlight -> primaire ; `<style id>` renommé pour que KDE ne remette pas la couleur du texte).
Sans ça, Notifications, Météo, Disques & périphériques, Configuration d'affichage, KDE Connect, presse-papiers, utilisateur,
volume, luminosité... venaient du thème parent en crème/bleu. Pour régénérer (après `add_papirus_ui.py`) :

    python3 tools/add_papirus_symbolic.py <dépôt papirus-icon-theme>

## Icônes d'interface Lucide (remplacement progressif de Papirus)
Les ~350 noms les plus visibles (navigation, édition, fichiers, média, volume, réseau, Wi-Fi, batterie, Bluetooth,
notifications, session, météo) sont redessinés avec **Lucide** (ISC), en orange Roudix. Le reste garde Papirus.
La table `nom freedesktop -> icône Lucide` est dans le script ; pour en ajouter, compléter `TABLE` puis lancer,
**après tous les autres scripts** (relancer `add_papirus_*` remet les versions Papirus) :

    python3 tools/add_lucide_ui.py <lucide-static/package>

## Gestionnaire de fichiers
`system-file-manager`, `org.kde.dolphin`, `file-manager` (et leurs alias : Nautilus, Thunar, PCManFM-Qt...) utilisent le
**dossier home Roudix** (`places/user-home`, orange) posé dans la tuile Roudix, comme les autres icônes d'apps.

## COSMIC (System76)
Le thème couvre aussi les noms attendus par COSMIC (`cosmic-icons`, libcosmic, cosmic-files, cosmic-settings, applets).
`python3 tools/check_cosmic.py <cosmic-icons>` compare les deux ; résultat actuel : **0 nom manquant** (665 noms).
Ce qui a été ajouté par `tools/add_cosmic.py <dépôt papirus-icon-theme>` (à lancer **après** `add_papirus_ui.py`,
`add_papirus_symbolic.py` et `extras*.py`, qui réécrivent les dossiers `symbolic/` et `Directories`) :

* **Symboliques** (`{16,22,24}/symbolic/*`) : ~50 noms COSMIC qui n'existent pas sous ce nom chez Papirus (`pencil-symbolic`,
  `pin-symbolic`, `view-fit-symbolic`, `window-new-symbolic`, `preferences-*-symbolic`, `network-wireless-secure-signal-*`,
  `plugged-into-power-symbolic`...) : copiés depuis l'équivalent Papirus déjà recoloré en orange Roudix.
* **Symboliques dessinées** (absentes de Papirus) : `grip-lines`, `insert-arrow`, `insert-ellipse`, `ratios`, `stroke-width`,
  `window-stack`, `navbar-open`, `navbar-closed`, `payment-card` (16 px, `currentColor`, primaire Roudix).
* **Emblèmes** (`{16,22,24}/emblems`) : `emblem-default|documents|favorite|important|photos|shared|synchronizing|system`
  de Papirus, recolorés en orange Roudix. Dossiers déclarés dans `index.theme`.
* **Types de fichiers** (liens symboliques dans `scalable/mimetypes`) : `text-x-json|xml|html|csv|c#|cheader|dockerfile|just|ron|godot|flatpak`,
  `package-x-deb|rpm`, `application-x-ebook|epub`, `text-x-generic-template`, `x-office`, `x-office-database`
  → pages Roudix existantes (même glyphes que sous KDE). `text-x-ron` utilise le glyphe JSON, `text-x-just` celui de Makefile.
* **Pages de réglages COSMIC** (`scalable/apps/preferences-*`, `chat`, `application-default`) : alias vers les tuiles
  `roudix-cosmic-settings-*` ou, à défaut, vers les tuiles Roudix équivalentes ; `devices/payment-card` (nouvelle tuile) et
  `audio-subwoofer*` (alias de `audio-speakers`).

## Ce qui n'est pas dessiné : le repli Roudix-Auto (Dux)
Le thème n'hérite plus de Papirus : `Inherits=Roudix-Auto,Adwaita,breeze,hicolor`. Les apps que le jeu statique ne connaît pas
(Zed, Stremio, Helium, Heroic…) sont **encadrées à la connexion** par `roudix-icons-regen`, qui lance le générateur
[Dux Icons](https://github.com/duxlabs-dev/dux-icons) (fork MIT dans `dux/`, voir `dux/NOTICE`) avec le style des tuiles Roudix
(carré arrondi, tuile `#2a211b` / `#f6ede3`, style `tinted` : tons orange qui gardent les détails ; les apps listées dans `colorApps` de `default.nix` restent en couleur ; `palettes/auto-*.json`) dans `~/.local/share/icons/Roudix-Auto`
(`Roudix-Light-Auto`). Le jeu statique passe toujours en premier ; Dux ne comble que les trous, avec l'icône réellement installée.
Papirus / Adwaita ne servent qu'à la génération, comme source de glyphes d'apps. Les glyphes gris des symboliques GNOME/Papirus
(`#444444`, `#241f31`…) sont repeints en orange pour rester lisibles sur la tuile.

La commande se lance aussi à la main : `roudix-icons-regen` (idempotente).

### Variante sans icônes converties (`roudix-icon-theme-no-imports`)
`nix build .#roudix-icon-theme-no-imports` retire les ~700 icônes d'apps converties de Tela/Papirus (GPL-3.0, `tools/strip_imported_apps.py`) :
ces apps sont alors dessinées par Dux d'après leur vraie icône. Rendu plus uniforme (un glyphe orange) et moins illustré que Tela converti,
voir `previews/preview-imported-vs-auto.png` (haut : Tela converti, bas : Dux). **Le thème reste en partie GPL-3.0** : les icônes d'interface
Papirus (actions / panel / status) et `add_papirus_gaps.py` en restent.

### Manques Papirus comblés
* **Dossiers de couleur** (`folder-<couleur>[-<type>]`, `user-<couleur>-home|home-open|desktop`, les 25 couleurs de papirus-folders) :
  dérivés des dossiers Roudix par décalage de teinte, même silhouette et même dégradé (`tools/add_folder_colors.py`, MIT).
* **Animations réseau** (`nm-stage*`), **émotes**, **emblèmes de synchro** (Nextcloud…), **haut-parleurs de test**, actions `financial-*`,
  symboliques Evince : copiés de Papirus et recolorés (`tools/add_papirus_gaps.py`, GPL-3.0).
* Non repris : applets Plasma, panneaux Deepin, logos d'autres distributions, `com.github.torikulhabib.mindi.*`, iPod.

## Utilisation dans Roudix
Le thème est un paquet Nix (`default.nix`, `nix build .#roudix-icon-theme`) branché sur l'option existante :

    roudix.iconTheme = "roudix";        # tuiles sombres
    roudix.iconTheme = "roudix-light";  # tuiles crème

(aussi dans `roudix-switcher`, page « Icon Theme »). Le défaut reste `"papirus"` ; Papirus-Roudix et Tela-Roudix
sont inchangés. Le thème n'hérite plus de Papirus : **Papirus n'a plus besoin d'être installé avec lui**. Il faut en revanche lancer
`roudix-icons-regen` à la connexion (service home-manager `systemd.user.services.roudix-icons-regen`, `ExecStart = "${roudix-icon-theme}/bin/roudix-icons-regen"`)
pour que les apps hors jeu statique reçoivent leur tuile.

Hors Roudix : copier `Roudix` (et/ou `Roudix-Light`) dans `~/.local/share/icons/` ; `index.theme` y hérite
d'Adwaita/Breeze (la version Nix le remplace par `Roudix-Auto`, généré par `roudix-icons-regen`).

## Compatibilité Qt / KDE (important)
Qt (QtSvg = SVG Tiny 1.2, donc Plasma, Dolphin, Kickoff, le panneau…) **ignore les `<svg>` imbriqués**.
Les icônes ne doivent donc jamais contenir de `<svg x= y= width= height= viewBox=>` dans la tuile : le glyphe est
placé avec `<g clip-path><g transform="translate() scale()">` (`tools/flatten_nested_svg.py`, utilisé par
`build_roudix.py` et `extras_complete.py`). Si des tuiles s'affichent vides sous KDE, lancer :

    python3 tools/flatten_nested_svg.py Roudix Roudix-Light

## Régénérer
`pip install svgelements` puis
`python3 tools/build_roudix.py <Tela-icon-theme> <simple-icons/package> <lucide-static/package> <roudix-logo.svg> <sortie> [<Papirus>/64x64/apps]`

Puis les retouches par-dessus (à relancer après chaque régénération) :

    python3 tools/extras.py                                              # dossier Bureau, zip à fermeture éclair, .nix
    python3 tools/extras_apps.py <simple-icons/package> <lucide-static/package>   # apps manquantes + icônes io.roudix.*
    python3 tools/extras_complete.py <Tela-icon-theme> <Papirus>/64x64/apps       # tous les noms Tela/Papirus restants
    python3 tools/extras_missing.py <lucide-static/package> <simple-icons/package> <Papirus>/Papirus-Dark   # dossiers, types de fichiers, périphériques encore absents
    python3 tools/add_cosmic.py <dépôt papirus-icon-theme>                        # noms COSMIC (symboliques, emblèmes, alias)
    python3 tools/add_lucide_ui.py <lucide-static/package>                        # interface Lucide, toujours en dernier

## Licences
**Attention : une partie du thème est en GPL-3.0** (icônes converties depuis Tela/Papirus). Détails et option « sans GPL » dans `LICENSES.md`.

## Ne rien laisser tomber sur Papirus
(Historique : avant le repli Roudix-Auto, Roudix héritait de Papirus-Dark / Papirus-Light ; une icône absente s'affichait donc aux
couleurs de Papirus.) `tools/extras_missing.py` couvre tous les **lieux**
(les 42 dossiers `folder-projects`, `folder-code`, `folder-github`, `folder-steam`, les variantes « ouvert »…), **périphériques**
et **types de fichiers** de Papirus-Dark que les autres scripts n'avaient pas : dossiers et tuiles aux glyphes Lucide ou aux logos
simple-icons, types de fichiers en alias vers une page Roudix (images, vidéos, archives, code…) ou en page à glyphe (ROM de jeux,
machines virtuelles, CAO, bases de données…).

    python3 tools/extras_missing.py --check <lucide-static/package> <simple-icons/package> <Papirus>/Papirus-Dark

liste ce qui manque encore (résultat actuel : **0** lieu, périphérique ou type de fichier ; les apps étaient déjà toutes couvertes).
Les dossiers `folder-<couleur>-*` de `papirus-folders` sont maintenant générés (voir « Manques Papirus comblés »).
