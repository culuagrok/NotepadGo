mathjax.global.js is MathJax 3.2.2 (npm package `mathjax-full`), by The MathJax
Consortium, under the Apache License 2.0 in LICENSE, bundled with esbuild
0.24 from entry.js: TeX input with the packages entry.js lists, SVG output
without a font cache, and MathJax's lite DOM adaptor, so it runs without a
browser. To update it, in a folder of its own:

    npm install mathjax-full@3 esbuild
    npx esbuild entry.js --bundle --minify --format=iife --target=es2017 --legal-comments=none --outfile=mathjax.global.js
