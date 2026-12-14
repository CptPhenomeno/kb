# Importing into Jira

`kb export --csv` prints a CSV file that Jira can import.

1. Run `kb export --csv --out jira.csv` (add IDs or `--status` to export only
   part of the board).
2. In Jira, open Import issues from CSV and upload the file.
3. In the mapping step, map `Issue Id` to the work item ID and `Parent Id` to
   the Parent field. kb always writes a parent row before its children, as
   the importer needs.
4. Map `Status` to Jira's status. The values are kb column labels (Backlog,
   To do, In progress, Review, Done) and must match statuses that exist in
   your workflow; Backlog or Review may not exist, so create them or change the
   mapping.
5. `Labels`, `Link Blocks` and `Link Relates` are repeated columns, one value
   per column; map each of them to the same Jira field.
6. Map `Story Points` by hand to your story points field, and check `Priority`
   and `Issue Type` against the values of your project.

The Description uses Jira wiki syntax. Depending on the importer it may show
as literal text, which is expected. Subtasks
of a task are listed in its description.
