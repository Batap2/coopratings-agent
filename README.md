# CoopRatings Agent

Appli Windows qui repère les jeux auxquels vous jouez et les ajoute toute seule à votre liste [CoopRatings](https://coopratings.duckdns.org), avec votre temps de jeu.

1. Téléchargez `CoopRatings-Agent.exe` dans la [dernière version](https://github.com/Batap2/coopratings-agent/releases/latest) et lancez-le (si Windows bloque : *Informations complémentaires* → *Exécuter quand même*).
2. Connectez-vous avec votre compte CoopRatings. C'est tout : l'appli démarre avec Windows et se met à jour seule.

## Désinstallation

Paramètres de Windows → *Applications* → *Applications installées* → *CoopRatings Agent* → *Désinstaller*, ou bouton *Désinstaller* dans la fenêtre de l'appli (clic sur son icône, à côté de l'horloge). L'appli retire son lancement au démarrage, déconnecte son accès au site et supprime son dossier (`%LOCALAPPDATA%\CoopRatingsAgent`).

## Vie privée

- **Envoyé au site** : le nom des jeux reconnus (ou de ce qui ressemble à un jeu, pour le vérifier), le jour et la durée de vos parties.
- **Jamais envoyé** : l'heure à laquelle vous jouez, les chemins et dossiers de votre PC, son nom, votre nom d'utilisateur Windows, les autres programmes ouverts.
- **GitHub** est contacté une fois par jour pour les mises à jour, sans donnée personnelle.
- Pour ne plus rien envoyer : *Se déconnecter*, *Arrêter l'appli* ou *Désinstaller*.

Détails : [Code signing policy](CODE_SIGNING_POLICY.md) (section *Privacy policy*).

## Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org). Voir la [Code signing policy](CODE_SIGNING_POLICY.md).

Licence MIT.
