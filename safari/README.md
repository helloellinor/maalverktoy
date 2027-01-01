# Rift in Safari

Double-click a word on a web page, and the page opens under the line with the
reader's word card in the gap. The extension is the folder `rift`.

## The folder

Safari loads a temporary extension from where it lies, so load it from
`~/Rift`, never from a checkout or a worktree that may go away. From the root
of the repository, the first time and after each change:

    go run ./cmd/rift

It writes the extension's files, deletes nothing, and names the other files it
left alone. An edit made in `~/Rift` to one of the extension's own files is
overwritten. A folder that holds something else than Rift is not touched.

## Loading it

1. Safari > Settings > Advanced: turn on «Show features for web developers».
   Once is enough.
2. Safari > Settings > Developer: press «Add Temporary Extension…», answer the
   question about unsigned extensions, and choose `Rift` in the home folder.
3. Safari > Settings > Extensions: check the version, turn Rift on and allow
   it on websites.

Safari removes a temporary extension when it quits, and after 24 hours
([Apple](https://developer.apple.com/documentation/safariservices/running-your-safari-web-extension)).
Then do steps 2 and 3 again. After an update of the folder while Rift is
loaded, reload it under Extensions.

## The key

Rift looks words up in the library, and needs a key for it:

1. In the library, press «Lesarar» (`/readers`). Under «Telefonar», press
   «Legg til telefon», then «Kopier». The key is shown only once.
2. Safari > Settings > Extensions > Rift > Settings: paste it under «Nykel»
   and press «Lagra».

The key lies in Safari's storage for the extension, not in the folder. Whether
it is still there when Rift is added again is not known; if the card says
«Nykelen vantar», make a new key and remove the old one with «Fjern».
