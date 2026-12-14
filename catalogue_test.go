package main

// catalogue_test.go : les tests de la collection (filtres, pagination).
// Lancer avec : go test ./...
// Ce fichier utilise des fonctions d'aide déjà écrites dans api_test.go
// (exemple, noms, nouvelleFausseAPI, nouvelleApp).

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestFiltreLangue : le filtre « langue » garde seulement les pays qui parlent cette langue.
func TestFiltreLangue(t *testing.T) {
	l := exemple()
	l[0].Langues = []string{"Français", "Wolof"} // Senegal
	l[1].Langues = []string{"Espagnol"}          // Spain
	l[2].Langues = []string{"Français"}          // France
	l[3].Langues = []string{"Français"}          // Mali

	if r := noms(Filtrer(l, Filtres{Langue: "Français"})); r != "Senegal,France,Mali" {
		t.Errorf("filtre langue : attendu Senegal,France,Mali, obtenu %s", r)
	}
}

// TestTroisFiltresCumules : la région, la langue et la population se combinent (ET).
func TestTroisFiltresCumules(t *testing.T) {
	l := exemple()
	l[0].Langues = []string{"Français"} // Senegal, Afrique, 18 M
	l[2].Langues = []string{"Français"} // France, Europe, 68 M
	l[3].Langues = []string{"Français"} // Mali, Afrique, 22 M

	f := Filtres{Langue: "Français", Region: "Africa", PopMin: 20_000_000}
	if r := noms(Filtrer(l, f)); r != "Mali" {
		t.Errorf("3 filtres cumulés : attendu Mali, obtenu %s", r)
	}
}

// TestLanguesPresentes : le menu déroulant contient les langues parlées dans au moins 2 pays.
func TestLanguesPresentes(t *testing.T) {
	l := exemple()
	l[0].Langues = []string{"Français", "Wolof"}
	l[2].Langues = []string{"Français"}
	l[3].Langues = []string{"Français"}

	opts := LanguesPresentes(l)
	if len(opts) != 1 || opts[0].Valeur != "Français" || opts[0].Texte != "Français (3 pays)" {
		t.Errorf("liste des langues : %+v", opts)
	}
}

// TestPaginationGardeLaLangue : le lien « page suivante » garde la langue, la région et le tri.
func TestPaginationGardeLaLangue(t *testing.T) {
	f := Filtres{Langue: "Français", Region: "Africa", Tri: "pop_desc", ParPage: 20}
	u, err := url.Parse(f.URL(2))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != "/collection" || q.Get("langue") != "Français" || q.Get("region") != "Africa" ||
		q.Get("tri") != "pop_desc" || q.Get("par") != "20" || q.Get("page") != "2" {
		t.Errorf("le lien de pagination perd des paramètres : %s", f.URL(2))
	}
}

// TestRouteCollection : la page /collection répond 200, et une langue inconnue donne une page 400.
func TestRouteCollection(t *testing.T) {
	srv, _ := nouvelleFausseAPI(t)
	app := nouvelleApp(t, srv.URL)

	cas := []struct {
		adresse string
		code    int
	}{
		{"/collection", 200},
		{"/collection?langue=Fran%C3%A7ais", 200},
		{"/collection?langue=Fran%C3%A7ais&region=Europe&pop_min=1000&par=20&page=2", 200},
		{"/collection?langue=Klingon", 400},
		{"/catalogue", 404}, // l'ancienne adresse n'existe plus
	}
	for _, c := range cas {
		rec := httptest.NewRecorder()
		app.routes().ServeHTTP(rec, httptest.NewRequest("GET", c.adresse, nil))
		if rec.Code != c.code {
			t.Errorf("%s : attendu %d, obtenu %d", c.adresse, c.code, rec.Code)
		}
	}

	// La page affiche bien le menu des langues (on cherche name="langue", sans accent).
	rec := httptest.NewRecorder()
	app.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/collection", nil))
	if !strings.Contains(rec.Body.String(), `name="langue"`) {
		t.Error("la page /collection devrait afficher le menu des langues")
	}
}
