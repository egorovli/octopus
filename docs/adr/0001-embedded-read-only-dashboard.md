# Serve the private dashboard from the collector image

The existing Go binary and container image will gain a dashboard run mode, but collection and HTTP serving will remain separate processes sharing the same SQLite database with the collector as the only writer. The dashboard will return a server-computed view model to an embedded HTML, CSS, JavaScript, and D3 interface; this avoids a second application stack and external runtime assets while isolating dashboard failures from continuous collection.
