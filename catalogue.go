package main

// catalogue.go : le « cerveau » de la collection. Il reçoit tous les pays et garde
// seulement ceux que le visiteur demande. Tout est fait en Go (pas par l'API) :
//   - recherche dans le nom (français et anglais) et la capitale, sans majuscules ni accents
//   - 3 filtres cumulables : région, langue parlée et population minimale
//   - 2 tris : par nom et par population (croissant / décroissant)
//   - pagination : 10, 20 ou 30 pays par page

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// TrisAutorises : les tris possibles, avec le texte affiché dans le menu.
var TrisAutorises = []Option{
	{"nom_asc", "Nom (A → Z)"},
	{"nom_desc", "Nom (Z → A)"},
	{"pop_desc", "Population (la plus grande)"},
	{"pop_asc", "Population (la plus petite)"},
}

// TaillesPage : le nombre de pays par page que le visiteur peut choisir.
var TaillesPage = []int{10, 20, 30}

// regionsFR : la traduction française des régions renvoyées par l'API.
var regionsFR = map[string]string{
	"Africa":     "Afrique",
	"Americas":   "Amériques",
	"Asia":       "Asie",
	"Europe":     "Europe",
	"Oceania":    "Océanie",
	"Antarctic":  "Antarctique",
	"Antarctica": "Antarctique",
}

// RegionFR : donne le nom français d'une région (ex. Africa → Afrique).
func RegionFR(region string) string {
	if fr, ok := regionsFR[region]; ok {
		return fr
	}
	if region == "" {
		return "—"
	}
	return region
}

// Option : un choix dans un menu déroulant (la valeur envoyée et le texte affiché).
type Option struct {
	Valeur string
	Texte  string
}

// Filtres : tout ce que le visiteur a choisi (lu dans l'adresse de la page).
type Filtres struct {
	Recherche string
	Region    string
	Langue    string
	PopMin    int64
	Tri       string
	Page      int
	ParPage   int
	Base      string // page qui affiche la liste : "/collection" (par défaut) ; Basma utilisera "/recherche"
}

// ErrParametre : l'erreur renvoyée quand un paramètre est invalide (→ page 400).
var ErrParametre = errors.New("paramètre invalide")

// LireFiltres : lit les choix du visiteur dans l'adresse et vérifie qu'ils sont valides.
// Par défaut : tri par nom, page 1, 10 pays par page.
func LireFiltres(v url.Values) (Filtres, error) {
	f := Filtres{
		Recherche: strings.TrimSpace(v.Get("q")),
		Region:    strings.TrimSpace(v.Get("region")),
		Langue:    strings.TrimSpace(v.Get("langue")),
		Tri:       "nom_asc",
		Page:      1,
		ParPage:   10,
	}
	if len([]rune(f.Recherche)) > 60 {
		return f, fmt.Errorf("%w : la recherche fait plus de 60 caractères", ErrParametre)
	}

	if s := strings.TrimSpace(v.Get("pop_min")); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 {
			return f, fmt.Errorf("%w : la population minimale doit être un nombre positif", ErrParametre)
		}
		f.PopMin = n
	}

	if s := v.Get("tri"); s != "" {
		if !triValide(s) {
			return f, fmt.Errorf("%w : tri « %s » inconnu", ErrParametre, s)
		}
		f.Tri = s
	}

	if s := v.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return f, fmt.Errorf("%w : le numéro de page doit être un entier ≥ 1", ErrParametre)
		}
		f.Page = n
	}

	if s := v.Get("par"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || !tailleValide(n) {
			return f, fmt.Errorf("%w : on peut afficher 10, 20 ou 30 pays par page", ErrParametre)
		}
		f.ParPage = n
	}
	return f, nil
}

// triValide : vérifie que le tri demandé existe.
func triValide(t string) bool {
	for _, o := range TrisAutorises {
		if o.Valeur == t {
			return true
		}
	}
	return false
}

// tailleValide : vérifie que le nombre par page est 10, 20 ou 30.
func tailleValide(n int) bool {
	for _, t := range TaillesPage {
		if t == n {
			return true
		}
	}
	return false
}

// sansAccents : remplace les lettres accentuées par des lettres simples (é → e).
var sansAccents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a",
	"ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ì", "i",
	"ô", "o", "ö", "o", "ó", "o", "ò", "o", "õ", "o",
	"ù", "u", "û", "u", "ü", "u", "ú", "u", "ñ", "n", "ÿ", "y",
)

// simplifier : met en minuscules et enlève les accents (« Sénégal » → « senegal »).
// Ainsi « SENEGAL », « sénégal » et « Senegal » donnent le même résultat.
func simplifier(s string) string {
	return sansAccents.Replace(strings.ToLower(s))
}

// Filtrer : garde seulement les pays qui respectent la recherche ET les 3 filtres.
func Filtrer(tous []Pays, f Filtres) []Pays {
	recherche := simplifier(f.Recherche)
	resultat := make([]Pays, 0, len(tous))
	for _, p := range tous {
		if recherche != "" && !correspond(p, recherche) {
			continue
		}
		if f.Region != "" && p.Region != f.Region {
			continue
		}
		if f.Langue != "" && !parleLangue(p, f.Langue) {
			continue
		}
		if p.Habitants() < f.PopMin {
			continue
		}
		resultat = append(resultat, p)
	}
	return resultat
}

// correspond : vrai si le texte cherché est dans le nom (français ou anglais) ou la capitale du pays.
func correspond(p Pays, recherche string) bool {
	for _, nom := range []string{p.Nom, p.NomOfficiel, p.Noms.Commun, p.Noms.Officiel} {
		if nom != "" && strings.Contains(simplifier(nom), recherche) {
			return true
		}
	}
	for _, c := range p.Capitales {
		if strings.Contains(simplifier(c), recherche) {
			return true
		}
	}
	return false
}

// Trier : range les pays selon le tri choisi (à égalité, par ordre alphabétique).
func Trier(liste []Pays, tri string) {
	nom := func(i int) string { return simplifier(liste[i].Nom) }
	sort.SliceStable(liste, func(i, j int) bool {
		switch tri {
		case "nom_desc":
			return nom(i) > nom(j)
		case "pop_asc":
			if liste[i].Population != liste[j].Population {
				return liste[i].Population < liste[j].Population
			}
		case "pop_desc":
			if liste[i].Population != liste[j].Population {
				return liste[i].Population > liste[j].Population
			}
		}
		return nom(i) < nom(j)
	})
}

// Resultat : une page de résultats (les pays à afficher et les liens de pagination).
type Resultat struct {
	Pays          []Pays
	Total         int
	Page          int
	NbPages       int
	Debut, Fin    int
	LienPrecedent string
	LienSuivant   string
	Pages         []LienPage
}

// LienPage : un numéro de page dans la barre de pagination.
type LienPage struct {
	Numero  int
	URL     string
	Actif   bool
	Ellipse bool
}

// Paginer : découpe la liste en pages et prépare les liens « Précédent » et « Suivant ».
// Si la page demandée n'existe pas, on affiche la dernière.
func Paginer(liste []Pays, f Filtres) Resultat {
	r := Resultat{Total: len(liste)}
	r.NbPages = (len(liste) + f.ParPage - 1) / f.ParPage
	if r.NbPages == 0 {
		r.NbPages = 1
	}
	r.Page = f.Page
	if r.Page > r.NbPages {
		r.Page = r.NbPages
	}
	debut := (r.Page - 1) * f.ParPage
	fin := debut + f.ParPage
	if fin > len(liste) {
		fin = len(liste)
	}
	r.Pays = liste[debut:fin]
	if len(liste) > 0 {
		r.Debut, r.Fin = debut+1, fin
	}

	if r.Page > 1 {
		r.LienPrecedent = f.URL(r.Page - 1)
	}
	if r.Page < r.NbPages {
		r.LienSuivant = f.URL(r.Page + 1)
	}
	// Numéros : 1 … (page-2 à page+2) … dernière
	dernierAjoute := 0
	for n := 1; n <= r.NbPages; n++ {
		if n == 1 || n == r.NbPages || (n >= r.Page-2 && n <= r.Page+2) {
			if dernierAjoute != 0 && n-dernierAjoute > 1 {
				r.Pages = append(r.Pages, LienPage{Ellipse: true})
			}
			r.Pages = append(r.Pages, LienPage{Numero: n, URL: f.URL(n), Actif: n == r.Page})
			dernierAjoute = n
		}
	}
	return r
}

// URL : refait l'adresse de la page en GARDANT la recherche, les filtres et le tri (pour la pagination).
func (f Filtres) URL(page int) string {
	v := url.Values{}
	if f.Recherche != "" {
		v.Set("q", f.Recherche)
	}
	if f.Region != "" {
		v.Set("region", f.Region)
	}
	if f.Langue != "" {
		v.Set("langue", f.Langue)
	}
	if f.PopMin > 0 {
		v.Set("pop_min", strconv.FormatInt(f.PopMin, 10))
	}
	v.Set("tri", f.Tri)
	v.Set("par", strconv.Itoa(f.ParPage))
	v.Set("page", strconv.Itoa(page))
	base := f.Base
	if base == "" {
		base = "/collection"
	}
	return base + "?" + v.Encode()
}

// parleLangue : vrai si la langue fait partie des langues parlées dans le pays.
func parleLangue(p Pays, langue string) bool {
	for _, l := range p.Langues {
		if l == langue {
			return true
		}
	}
	return false
}

// LanguesPresentes : la liste des langues pour le menu déroulant.
// On garde les langues parlées dans au moins 2 pays, avec le nombre de pays, par ordre alphabétique.
func LanguesPresentes(tous []Pays) []Option {
	compte := map[string]int{}
	for _, p := range tous {
		for _, l := range p.Langues {
			compte[l]++
		}
	}
	var noms []string
	for l, n := range compte {
		if n >= 2 {
			noms = append(noms, l)
		}
	}
	sort.Slice(noms, func(i, j int) bool { return simplifier(noms[i]) < simplifier(noms[j]) })
	options := make([]Option, len(noms))
	for i, l := range noms {
		options[i] = Option{Valeur: l, Texte: fmt.Sprintf("%s (%d pays)", l, compte[l])}
	}
	return options
}

// RegionsPresentes : la liste des régions pour le menu déroulant.
func RegionsPresentes(tous []Pays) []Option {
	vues := map[string]bool{}
	var noms []string
	for _, p := range tous {
		if p.Region != "" && !vues[p.Region] {
			vues[p.Region] = true
			noms = append(noms, p.Region)
		}
	}
	sort.Slice(noms, func(i, j int) bool { return RegionFR(noms[i]) < RegionFR(noms[j]) })
	options := make([]Option, len(noms))
	for i, n := range noms {
		options[i] = Option{Valeur: n, Texte: RegionFR(n)}
	}
	return options
}

// ---------- Chiffres de la page d'accueil (calculés par le serveur) ----------

// Statistiques : les chiffres affichés sur la page d'accueil.
type Statistiques struct {
	NbPays          int
	NbRegions       int
	PopulationTotal int64
	PlusPeuple      Pays
	PlusGrand       Pays
	PlusPetit       Pays
	NbEnclaves      int
	Vedettes        []Pays
}

// CalculerStatistiques : calcule les chiffres de l'accueil en parcourant tous les pays une seule fois.
func CalculerStatistiques(tous []Pays) Statistiques {
	s := Statistiques{NbPays: len(tous), NbRegions: len(RegionsPresentes(tous))}
	for i, p := range tous {
		s.PopulationTotal += p.Habitants()
		if p.Enclave {
			s.NbEnclaves++
		}
		if i == 0 || p.Population > s.PlusPeuple.Population {
			s.PlusPeuple = p
		}
		if i == 0 || p.Superficie > s.PlusGrand.Superficie {
			s.PlusGrand = p
		}
		if p.Superficie > 0 && (s.PlusPetit.Superficie == 0 || p.Superficie < s.PlusPetit.Superficie) {
			s.PlusPetit = p
		}
	}
	// 6 pays « vedettes » : les plus peuplés.
	copie := append([]Pays(nil), tous...)
	Trier(copie, "pop_desc")
	if len(copie) > 6 {
		copie = copie[:6]
	}
	s.Vedettes = copie
	return s
}

// trierTextes : range des textes par ordre alphabétique (utilisé dans api_pays.go).
func trierTextes(t []string) { sort.Strings(t) }
