<#
.SYNOPSIS
PowerShell script for building the workerkit website HTML with pandoc.

.DESCRIPTION
The same pages and filters as website.mak, which is the reference: it also
copies README.md to index.md and writes .well-known/toc.opml with toc.bash,
and this script does neither. Keep the page list in step with PAGE_ORDER in
website.mak. This script has not been run: there is no pwsh on the machine it
was written on.
#>
$project = "workerkit"
Write-Output "Building website for ${project}"
$pandoc = Get-Command pandoc | Select-Object -ExpandProperty Source

$topics = @("index", "project", "repo", "deps", "release", "codemeta", "handoff", "todo", "todofile")
$pages = @("README.md", "wk.1.md") + ($topics | ForEach-Object { "wk-$_.1.md" }) +
    @("TODO_SPEC.md", "INSTALL.md", "INSTALL_NOTES_macOS.md", "INSTALL_NOTES_Windows.md", "CHANGES.md", "about.md")

foreach ($mdPage in $pages) {
    $name = [System.IO.Path]::GetFileNameWithoutExtension($mdPage)
    $htmlPage = "$name.html"
    $published = $mdPage
    if ($name -eq "README") {
        $htmlPage = "index.html"
        $published = "index.md"
    }
    & $pandoc "--metadata" "title=$name" "-V" "markdown-source=$published" "-s" "--to" "html5" $mdPage "-o" $htmlPage `
        "--lua-filter=links-to-html.lua" `
        "--lua-filter=add-col-scope.lua" `
        "--template=page.tmpl"
}
