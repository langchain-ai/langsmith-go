# Tracing custom view example

Run the commands from this directory. The sample includes the editable
component in `View.tsx` and the JavaScript that LangSmith runs in `View.js`.

```sh
langsmith tracing-views create --name "Tracing example" \
  --source @file://View.tsx --compiled @file://View.js --runtime-version 2
```

Save the ID returned by create as `view_id`. To rebuild the JavaScript
after editing `View.tsx`, run these commands from a copy of the sample directory.

```sh
npm install --no-save --package-lock=false sucrase@3.35.1
node build.cjs
```

The script uses the same transform settings as the LangSmith editor.
Upload both files again.

```sh
langsmith tracing-views update --view-id "$view_id" \
  --source @file://View.tsx --compiled @file://View.js
```

To change the name, use `update --view-id "$view_id" --name "New name"`.
Pass `--agent-id` when creating a view for an agent or filtering the list.
Get, update, and delete use the saved view ID.
