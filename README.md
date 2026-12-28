# Exemple de cours Go et Flutter

Installer Go 1.24 (ou plus), Docker et le SDK Flutter.

## Windows

### Go

[Télécharger Go 1.24+](https://go.dev/dl/).
Installer puis vérifier l’installation avec `go version`.

Installer le debugger : `go install github.com/go-delve/delve/cmd/dlv@latest`

[Installer curl](https://curl.se/windows/) et l'ajouter dans `PATH`.

### Docker Desktop

[Installer Docker Desktop](https://docs.docker.com/desktop/setup/install/windows-install/)

```
docker compose version
docker run --rm hello-world
```

### Flutter

Télécharger le [SDK Windows](https://docs.flutter.dev/install/archive).
Extraire le fichier ZIP ans un répertoire utilisateur (sans espace dans le nom). 
L’extraction y crée un dossier `flutter`. Ajouter `CHEMIN\VERS\flutter\bin` à `$PATH`(voir [installation manuelle de Flutter](https://docs.flutter.dev/install/manual))
Pour générer des applications Windows desktop, installer Visual Studio avec **Développement Desktop en C++** ([voir doc](https://docs.flutter.dev/platform-integration/windows/setup)). 
Pour les applis web, installer Chrome.

```
flutter --version
flutter doctor -v
flutter devices
```

## Linux (Debian et dérivés)

## Go & Docker

```
sudo apt update
sudo apt install ca-certificates curl git unzip xz-utils zip libglu1-mesa golang docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
```

Vérifier :

```bash
go version
sudo systemctl enable --now docker
docker compose version
docker run --rm hello-world
```

Note : vous devez configurer votre machine pour utiliser docker sans sudo.


### Flutter

[Télécharger Flutter](https://docs.flutter.dev/install/archive).
[Installation manuelle de Flutter](https://docs.flutter.dev/install/manual).

```
cd $HOME
tar -xf /chemin/vers/flutter.tar.xz"
```

Ajouter cette ligne à la fin de `~/.bashrc` puis ouvrir un nouveau terminal. 

```bash
export PATH="$HOME/flutter/bin:$PATH"
```

Pour générer des applications Linux desktop installer LLVM/clang :

```bash
sudo apt install clang cmake ninja-build pkg-config libgtk-3-dev libstdc++-12-dev
```

Pour les applications web installer Chrome. 

```bash
flutter --version
flutter doctor -v
flutter devices
```

