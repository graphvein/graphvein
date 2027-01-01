// The components that show a file with a line and have neither the code icon nor
// the editor's logo there, each with its reason. The test beside this file reads
// the source and fails for a place without either.

const MAP = "A selected row opens the panel, which shows the code of its line.";
const SENTENCE = "The place stands inside a sentence, where icons would break the text. The line number opens the editor.";
const CHOICE = "The place belongs to a choice, which can hold no further button.";
const OWN_ROW = "The row has the two icons in its last column.";
const SETTINGS = "The place is a line of graphvein.yaml, whose value the page shows and changes.";
const PART = "Writes the text of a place. The row around it has the icons.";

export const WITHOUT_PAIR: Readonly<Record<string, string>> = {
  // Texts that other components show.
  "components/PathTail.tsx#PathTail": PART,
  "components/PlacePair.tsx#placeName": PART,
  "sections/api/CallersTable.tsx#peekName": PART,
  "sections/api/UncalledEvidence.tsx#place": PART,
  "sections/api/parts.tsx#WrappedPath": PART,
  "sections/explorer/chipLinks.tsx#chipAction": PART,
  "sections/explorer/chipLinks.tsx#chipLinkKey": PART,
  "sections/project/ProjectSection.tsx#Place": PART,
  "sections/schema/parts.tsx#fileLine": PART,
  "sections/api/CallerRow.tsx#CallerRow": OWN_ROW,
  "sections/api/GapSheet.tsx#copyText": "The text goes to the clipboard.",
  "sections/overview/agent/References.tsx#Row": "A click on the row shows the code beside the list. The row has the editor's logo.",

  // Places in sentences.
  "components/Assumptions.tsx#Item": SENTENCE,
  "components/Assumptions.tsx#Only": SENTENCE,
  "components/Places.tsx#PlaceNames": SENTENCE,
  "components/Places.tsx#usePlaces": SENTENCE,
  "sections/explorer/MiddlewareSection.tsx#Group": SENTENCE,
  "sections/explorer/items.tsx#MiddlewareItems": SENTENCE,
  "sections/explorer/reasons.tsx#Reason": SENTENCE,
  "components/NameService.tsx#ServiceContradiction": "The sentence names two lines that disagree. Both open from the panel that names the service.",
  "sections/api/RouteShapeBlock.tsx#RouteShapeBlock": "The sentence lists where reading stopped, often several functions at once.",
  "sections/explorer/OperationDetail.tsx#Markers": "The sentence lists where reading stopped, often several functions at once.",
  "sections/explorer/chips.tsx#chainText": "The text is a tooltip, which can hold no icon.",
  "sections/explorer/PathValues.tsx#keyLabel": "The code of this place stands directly above its name.",
  "sections/explorer/PathValues.tsx#MountMeaning": "The code of this place stands directly above the sentence.",
  "sections/unread/Questions.tsx#SuggestedLine": "The sentence names a route and links to its page, which has both icons.",
  "sections/decisions/RecordView.tsx#CodeNamed": "The line is one of the decision record, whose text stands below.",

  // Choices.
  "components/NameService.tsx#NamePanel": CHOICE,
  "components/ServiceAddress.tsx#at": CHOICE,
  "sections/api/login/MarkPanel.tsx#MarkPanel": "The place belongs to a choice. The login check above the choices has both icons for the same functions.",
  "sections/explorer/tryit/EnvironmentBar.tsx#Picker": CHOICE,
  "sections/project/ManifestEditor.tsx#ManifestEditor": "The list shows the settings a suggestion rests on, with their values. The code adds nothing to them.",

  // Full rows, and lists that open a detail.
  "sections/changes/ImpactTab.tsx#ImpactBody": "The row has the name, the source, the line and the reason of a use that is not certain. A further icon would crowd it.",
  "sections/changes/ImpactTab.tsx#RowPlace": "The row has the name, the distance, the place, the confidence and up to two markers in two lines. A further icon would crowd it.",
  "sections/explorer/PathValues.tsx#ConflictList": "The line lists all routes of a conflict, one after the other. Each of them has its own page.",
  "sections/schema/Objects.tsx#ObjectRow": "A click on the row opens the object, whose heading has both icons.",
  "sections/schema/TableList.tsx#Row": "A click on the row opens the table, whose heading has both icons.",
  "sections/schema/ColumnGrid.tsx#columnFact": "The text is a tooltip, which can hold no icon. The opened column has the editor's link.",
  "sections/schema/TableDetail.tsx#reasonItem": "The place is a link to the editor in a small window of reasons. The table's heading has the code icon.",
  "sections/schema/TableDetail.tsx#siteItem": "The place is a link to the editor in a small window of reasons. The table's heading has the code icon.",
  "sections/schema/RowChip.tsx#claimSources": "The text is a tooltip, which can hold no icon.",
  "sections/unread/Questions.tsx#Environments": "The table compares the values of one variable across files, and each value stands in it. The files are env files.",

  // The code or its text is shown already.
  "shell/FilePanel.tsx#FilePanel": "The panel shows the file itself and has the editor's button.",
  "shell/JumpTo.tsx#Where": "The panel beside the list shows the code of the chosen result, with the editor's button.",
  "shell/TextResults.tsx#TextResults": "The panel beside the list shows the code of the chosen result, with the editor's button.",

  // Settings.
  "components/NameService.tsx#ServiceNaming": SETTINGS,
  "sections/settings/SettingsSection.tsx#ElsewhereRow": SETTINGS,
  "sections/settings/SettingsSection.tsx#KeyRow": SETTINGS,
  "sections/settings/SettingsSection.tsx#LinkTemplateRow": SETTINGS,
  "sections/settings/SettingsSection.tsx#OtherKeys": SETTINGS,
  "sections/settings/SettingsSection.tsx#WrappersRow": SETTINGS,
  "sections/unread/Questions.tsx#declaredHits": SETTINGS,

  // The architecture map, which is built anew.
  "sections/architecture/layers/LayerDrawer.tsx#LayerDrawer": "The buttons stand once at the heading of each file; a selected row opens the panel, which has them for its line.",
  "sections/architecture/Cards.tsx#MemberCard": MAP,
  "sections/architecture/Cards.tsx#RowView": MAP,
  "sections/architecture/ChainPanel.tsx#where": MAP,
};
