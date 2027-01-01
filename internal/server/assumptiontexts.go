package server

// This file holds what a reader is told about the assumptions of the database
// tables (docs/contract/claims/export.md, row XL-5): one sentence per id for the Schema view, the API,
// the MCP tools and the files. The contract documents state each assumption with
// the rule and versions behind it. Several of them are one sentence here.

const (
	assumeVersions = "The program and its database tool have the versions that the project's files name."
	assumeRules    = "The versions in use define tables in the same way as the versions that Graphvein was checked with."
	assumeSource   = "Graphvein took the rules for this kind of database from the source code of the tool and did not check them against a real database."
	assumeMigrated = "Every migration ran on the database without an error, in order, and nothing else changed the tables."
	assumeCreated  = "The database was created from this code or from migrations that match it, and nothing else changed the tables."
	assumeKind     = "The database is of the kind that the code names, such as PostgreSQL or SQLite."
	assumeNoChange = "The program does not change these definitions while it runs."
	assumeLoads    = "The code that defines the tables builds and loads without an error."
	assumeSettings = "The settings that Graphvein found are the ones the database tool uses."
	assumeCurrent  = "The generated schema file matches the database after its last migration, and nobody changed the file by hand."
	assumeOther    = "The database matches the code in every point that Graphvein could not check."
)

// assumptionTexts are the sentences by id. An id without one has the text of its
// contract, which TestAssumptionTexts holds to the same rules.
var assumptionTexts = map[string]string{
	"E1": assumeMigrated, "E2": assumeMigrated, "E3": assumeMigrated, "E5": assumeMigrated, "E7": assumeMigrated, "E8": assumeMigrated,
	"E4": "The database uses PostgreSQL's default settings, so a name without a schema stands for the schema public.",
	"E6": "The database user that runs the migrations is not a superuser.",

	"AL-A1": "The conditions in the migrations turn out as the earlier migrations suggest.",
	"AL-A2": "What the migrations run inside a try block worked without an error.",
	"AL-A3": "The program's own functions that the conditions in the migrations call do not change the database.",
	"AL-V1": assumeVersions, "AL-V2": assumeMigrated, "AL-V4": assumeSettings, "AL-V5": assumeSettings, "AL-V6": assumeMigrated,
	"AL-V3": "The code does not say which kind of database it uses, so Graphvein lists only what holds for every kind.",

	"DI-V1": assumeVersions, "DI-V2": assumeCurrent, "DI-V4": assumeKind, "DI-V5": assumeSettings, "DI-V6": assumeRules, "DI-V7": assumeCurrent, "DI-V8": assumeRules, "DI-V9": assumeRules,
	"DI-V3": "No column has a type that was defined in the database itself (a domain).",

	"DR-V1": assumeVersions, "DR-V2": assumeCreated, "DR-V4": assumeKind, "DR-V5": assumeSettings, "DR-V6": assumeSource,
	"DR-V7": "This preview of Drizzle creates the same tables and columns as the preview that Graphvein checked.",
	"DR-V3": "The program writes column names in the same way (casing) as the settings of the database tool say.",

	"GO-V1": assumeVersions, "GO-V2": assumeCreated, "GO-V3": assumeKind, "GO-V4": assumeNoChange, "GO-V5": assumeSource, "GO-V6": assumeNoChange, "GO-V7": assumeLoads,

	"PR-V1": assumeVersions, "PR-V2": assumeCreated, "PR-V3": assumeKind, "PR-V4": assumeSettings, "PR-V6": assumeSource,
	"PR-V5": "The address of the database names no schema, or the schema public.",

	"SQ-V1": assumeVersions, "SQ-V2": assumeCreated, "SQ-V3": assumeNoChange, "SQ-V4": assumeKind, "SQ-V5": assumeNoChange, "SQ-V6": assumeSource,

	"SA-V1": assumeVersions, "SA-V2": assumeLoads, "SA-V3": assumeNoChange, "SA-V4": assumeCreated, "SA-V5": assumeNoChange,
	"SA-V6": "The models do not say which kind of database they are for. Where SQLite and PostgreSQL differ, Graphvein lists both.",
	"SA-V7": "A column has the name of its attribute where Graphvein could not read the whole call that defines it.",

	"V1": assumeRules, "V2": assumeRules, "V3": assumeLoads, "V4": assumeNoChange, "V6": assumeNoChange, "V7": assumeLoads,

	"TO-V1": assumeVersions, "TO-V2": assumeCreated, "TO-V4": assumeKind, "TO-V5": assumeNoChange, "TO-V6": assumeSource, "TO-V9": assumeRules, "TO-V10": assumeRules,
	"TO-V3": "The TypeScript settings that Graphvein found are the ones the program is built with.",
	"TO-V7": "The database has the schemas that the code names.",
	"TO-V8": "The program loads the settings that its database configuration reads.",

	"SB-V1": "The Supabase project that the code talks to is the one that this project's migrations describe.",
	"SB-V6": "The file with the generated Supabase types was made from the database that the code uses, and it is up to date.",

	"TA-V1":  "The program sends its SQL to the database that these tables describe.",
	"TA-V2":  "A model uses the table name that the code or the library's naming rule gives it, and the program does not change that name.",
	"TA-V3a": "The object that the function calls is a Prisma client, as the calls made on it suggest.",
	"TA-V3b": "The object that the function calls is a Drizzle database or transaction, as the calls made on it suggest.",
	"TA-V3c": "The object that the function calls is a SQLAlchemy session or connection, as its name suggests.",
	"TA-V4":  "Names in the program's SQL follow PostgreSQL's defaults: the schema public, and lower case unless quoted.",
	"TA-V5":  "The function that the object comes from returns an object of the class that its return annotation names.",
	"TA-V6":  "The object that the function calls is the Prisma client that other code of the same package imports from the package that makes it.",
}

// assumptionTitles are the short names of assumptions whose contract title is
// about Graphvein's own rules.
var assumptionTitles = map[string]string{
	"E1": "What the migrations use", "E6": "Rights of the database user",
	"AL-V1": "Library versions", "DI-V1": "Library versions", "DR-V1": "Library versions", "GO-V1": "Library versions", "PR-V1": "Library versions", "SA-V1": "Library versions", "SQ-V1": "Library versions", "TO-V1": "Library versions",
	"AL-V3": "Kind of database", "DI-V4": "Kind of database", "DR-V4": "Kind of database", "GO-V3": "Kind of database", "PR-V3": "Kind of database", "SA-V6": "Kind of database", "SQ-V4": "Kind of database", "TO-V4": "Kind of database",
	"DR-V6": "Rules from the source code", "GO-V5": "Rules from the source code", "PR-V6": "Rules from the source code", "SQ-V6": "Rules from the source code", "TO-V6": "Rules from the source code",
	"DI-V6": "Versions checked", "DI-V8": "Versions checked", "DI-V9": "Versions checked", "DR-V7": "Versions checked", "TO-V9": "Versions checked", "TO-V10": "Versions checked",
	"V6": "No change while running", "TO-V8": "Settings are loaded", "V7": "Import succeeds",
}

// assumptionText is the sentence of an assumption of the catalogue.
func assumptionText(id string) string {
	catalogueOnce.Do(buildCatalogue)
	for _, a := range catalogue.Assumptions {
		if a.ID == id {
			return a.Text
		}
	}
	return assumeOther
}
