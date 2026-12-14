package data
package main

// recherche.go : la logique et la page de résultats « /recherche ».
//
// Le principe : on cherche un texte dans le nom (français, anglais, officiel)
// et dans la capitale des pays, sans tenir compte des majuscules ni des accents.
// On réutilise les outils de catalogue.go : LireFiltres, simplifier,
// correspond, Trier et Paginer (aucun code n'est copié).

import (
	"net/http"
	"net/url"
)

// LireRecherche lit les paramètres de l'adresse (q, tri, page, par) et les vérifie.
// Si un paramètre est invalide (recherche de plus de 60 caractères, page = "abc"…),
// elle renvoie une erreur ErrParametre : le serveur affichera alors la page 400.
func LireRecherche(v url.Values) (Filtres, error) {
	f, err := LireFiltres(v)
	// Les liens de pagination doivent mener à /recherche (et non à /collection).
	f.Base = "/recherche"
	return f, err
}

// Rechercher garde les pays dont un nom ou une capitale contient le texte cherché.
// « maroc », « Morocco » et « Rabat » trouvent tous le Maroc.
// Un texte vide ne renvoie rien : on n'affiche pas les 250 pays.
func Rechercher(tous []Pays, texte string) []Pays {
	terme := simplifier(texte) // minuscules + sans accents : « Sénégal » → « senegal »
	if terme == "" {
		return nil
	}
	// On crée une NOUVELLE liste : on ne modifie jamais le cache de l'API.
	var trouves []Pays
	for _, p := range tous {
		if correspond(p, terme) { // fonction définie dans catalogue.go
			trouves = append(trouves, p)
		}
	}
	return trouves
}

// ResultatsRecherche fait tout le travail : chercher, trier, puis découper en pages.
// Elle renvoie un Resultat (Pays, Total, NbPages, LienPrecedent, LienSuivant, Pages),
// le même type que celui du catalogue, donc la pagination fonctionne pareil.
func ResultatsRecherche(tous []Pays, f Filtres) Resultat {
	f.Base = "/recherche" // sécurité : les liens pointent toujours vers /recherche
	trouves := Rechercher(tous, f.Recherche)
	Trier(trouves, f.Tri) // sans risque : « trouves » est notre propre copie
	return Paginer(trouves, f)
}

// DonneesRecherche : ce qu'affiche la page recherche.html.
type DonneesRecherche struct {
	Filtres  Filtres
	Resultat Resultat
	Tailles  []int // 10, 20, 30 pour le menu « Par page »
}

// recherche : la page GET /recherche.
//  1. lit et vérifie l'adresse (sinon page 400) ;
//  2. si le champ est vide, affiche juste le formulaire et un message ;
//  3. sinon récupère les pays, cherche, trie, découpe en pages et affiche.
func (app *App) recherche(w http.ResponseWriter, r *http.Request) {
	f, err := LireRecherche(r.URL.Query())
	if err != nil {
		app.erreur(w, http.StatusBadRequest, "Paramètre invalide", err.Error())
		return
	}

	donnees := DonneesRecherche{Filtres: f, Tailles: TaillesPage}

	// On appelle l'API seulement s'il y a quelque chose à chercher.
	if f.Recherche != "" {
		tous, err := app.api.TousLesPays(r.Context())
		if err != nil {
			app.erreurAPI(w, err)
			return
		}
		donnees.Resultat = ResultatsRecherche(tous, f)
	}

	app.afficher(w, http.StatusOK, "recherche", Vue{
		Titre: "Recherche", Actif: "recherche", Donnees: donnees,
	})
}
