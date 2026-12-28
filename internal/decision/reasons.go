package decision

import "github.com/graphvein/graphvein/internal/mentions"

// Reason says why something was not read or not followed. ReasonTexts holds
// the sentence a view shows for it.
type Reason = mentions.Reason

// The reasons.
const (
	NoTitle          Reason = "no_title"
	NoStatus         Reason = "no_status"
	StatusEmpty      Reason = "status_empty"
	StatusUnfilled   Reason = "status_not_filled_in"
	StatusOwnWords   Reason = "status_own_words"
	StatusSaysMore   Reason = "status_says_more"
	StatusTwice      Reason = "status_twice"
	StatusBadYAML    Reason = "status_bad_yaml"
	StatusElsewhere  Reason = "status_elsewhere"
	StatusReplaced   Reason = "status_replaced"
	NoDate           Reason = "no_date"
	DateFromName     Reason = "date_from_file_name"
	DateOtherForm    Reason = "date_other_form"
	Template         Reason = "template"
	Index            Reason = "index"
	Translation      Reason = "translation"
	TestData         Reason = "test_data"
	Document         Reason = "document"
	OtherFormat      Reason = "other_format"
	NoReference      Reason = "no_reference"
	ReferenceOutside Reason = "reference_outside"
	ReferenceMissing Reason = "reference_missing"
	ReferenceSeveral Reason = "reference_several"
	ReferenceItself  Reason = "reference_itself"
	ReferenceUnread  Reason = "reference_not_read"
	ReferenceSeries  Reason = "reference_other_series"
	RecordNotInForce Reason = "record_not_in_force"
	TooLarge         Reason = "too_large"
	TimeLimit        Reason = "time_limit"
	NamesTimeLimit   Reason = "names_time_limit"
	FileMissing      Reason = mentions.FileMissing
	FileSeveral      Reason = mentions.FileSeveral
	RouteMissing     Reason = mentions.RouteMissing
	RouteSeveral     Reason = mentions.RouteSeveral
	ServiceSeveral   Reason = mentions.ServiceSeveral
)

// ReasonTexts are the sentences shown to users, one per reason.
var ReasonTexts = map[Reason]string{
	NoTitle:          "The file has no title that Graphvein reads, so its file name is shown.",
	NoStatus:         "Status not read. The file states none in the places where records usually do.",
	StatusEmpty:      "Status not read. The file has a status field without a value.",
	StatusUnfilled:   "Status not read. The status field still holds the text of the template.",
	StatusOwnWords:   "The status is shown as the file writes it. It is not grouped with accepted, proposed or other states.",
	StatusSaysMore:   "The status section has more than one line that states a status or a change. Read them together.",
	StatusTwice:      "The file states more than one status, and they differ. Read them together.",
	StatusBadYAML:    "Status not read. The YAML fields of this record cannot be read, because their YAML is not valid.",
	StatusElsewhere:  "Status not read. The file speaks of its status in a form that Graphvein does not read, so your declaration in graphvein.yaml is not applied.",
	StatusReplaced:   "Status not read. The file states none, and another record replaces this one, so your declaration in graphvein.yaml is not applied.",
	NoDate:           "Date not read. The file states none in the places where records usually do.",
	DateFromName:     "This date is part of the file name. The file itself states none.",
	DateOtherForm:    "The date is shown as the file writes it. Records are not sorted by it.",
	Template:         "This file is a template for new records.",
	Index:            "This file is an overview of the folder.",
	Translation:      "This file is a translation of another record.",
	TestData:         "This file is test data.",
	Document:         "This file states no status, so it is listed as a document, not as a decision.",
	OtherFormat:      "Graphvein reads records in Markdown and AsciiDoc. This file has another format.",
	NoReference:      "The text does not name the other record in a form Graphvein can follow.",
	ReferenceOutside: "The link is a web address, which Graphvein does not follow.",
	ReferenceMissing: "No record with this name or number was found.",
	ReferenceSeveral: "Several records have this name or number.",
	ReferenceItself:  "The reference leads to the record itself.",
	ReferenceUnread:  "Graphvein cannot follow this kind of reference.",
	ReferenceSeries:  "This folder holds another kind of record than the reference names, for example ADRs and not RFCs.",
	RecordNotInForce: "This record is not accepted, so the other record still counts.",
	TooLarge:         "This file is larger than 512 KB, so Graphvein does not read it as a record.",
	TimeLimit:        "Not read. Reading the records of this repository took longer than the time limit of one minute.",
	NamesTimeLimit:   "What this record names was not read to the end. Reading the records of this repository took longer than the time limit of one minute.",
	FileMissing:      mentions.ReasonTexts[mentions.FileMissing],
	FileSeveral:      mentions.ReasonTexts[mentions.FileSeveral],
	RouteMissing:     mentions.ReasonTexts[mentions.RouteMissing],
	RouteSeveral:     mentions.ReasonTexts[mentions.RouteSeveral],
	ServiceSeveral:   mentions.ReasonTexts[mentions.ServiceSeveral],
}
