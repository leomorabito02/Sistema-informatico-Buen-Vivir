// Compila el servidor de cv-renderer en un solo archivo con sus dependencias adentro,
// para que la imagen Docker no necesite node_modules.
//
// css-tree lee JSON con createRequire en tiempo de ejecución: el plugin cambia esos
// require("...json") por imports estáticos para que queden dentro del bundle.
//
// Uso: pnpm run build:server   (salida: dist/server/server.mjs)
import { build } from "esbuild";
import { copyFile, mkdir, readFile } from "node:fs/promises";
import path from "node:path";

const outfile = process.argv[2] || "dist/server/server.mjs";

const RUNTIME_ASSETS = [
  {
    matchInput: /[\\/]unicode-properties[\\/]binaryTrie\.node\.m?js$/,
    srcRel: "data.trie",
    destRel: "data.trie",
  },
  {
    matchInput: /[\\/]pdfkit[\\/]js[\\/]pdfkit\.node\.m?js$/,
    srcRel: "data/sRGB_IEC61966_2_1.icc",
    destRel: "data/sRGB_IEC61966_2_1.icc",
  },
];

/**
 * Copies runtime assets loaded via import.meta.url by bundled dependencies next to outfile.
 */
async function copyRuntimeAssets(inputs, outFilePath) {
  const outDir = path.dirname(outFilePath);
  const inputPaths = Object.keys(inputs);
  await Promise.all(
    RUNTIME_ASSETS.map(async (asset) => {
      const matchedInput = inputPaths.find((inputPath) => asset.matchInput.test(inputPath));
      if (!matchedInput) return;
      const srcPath = path.join(path.dirname(matchedInput), asset.srcRel);
      const destPath = path.join(outDir, asset.destRel);
      await mkdir(path.dirname(destPath), { recursive: true });
      await copyFile(srcPath, destPath);
    }),
  );
}

const jsonEnTiempoDeEjecucion = {
  name: "json-en-tiempo-de-ejecucion",
  setup(b) {
    // Solo los paquetes que lo necesitan: abrir todo node_modules agota los
    // descriptores de archivo (miles de íconos).
    b.onLoad({ filter: /[\\/]node_modules[\\/](css-tree|pdfkit)[\\/].*\.m?js$/ }, async (args) => {
      const src = await readFile(args.path, "utf8");
      // require("x.json") (css-tree) y require$1("#standard-fonts/Helvetica")
      // (pdfkit: import interno resuelto por el mapa "imports" del paquete).
      const patron = /\brequire(?:\$\d+)?\(\s*['"]((?:[^'"]+\.json)|(?:#[^'"]+)|(?:\.\/standard-fonts\/[^'"]+))['"]\s*\)/g;
      if (!src.includes("createRequire") || !patron.test(src)) {
        return undefined;
      }
      patron.lastIndex = 0;
      const imports = [];
      const contents = src.replace(patron, (_, ruta) => {
        const id = `__json${imports.length}`;
        imports.push(`import ${id} from ${JSON.stringify(ruta)};`);
        return id;
      });
      return { contents: imports.join("\n") + "\n" + contents, loader: "js" };
    });
  },
};

const result = await build({
  entryPoints: ["src/renderer/server.ts"],
  bundle: true,
  platform: "node",
  format: "esm",
  target: "node22",
  outfile,
  metafile: true,
  logLevel: "warning",
  plugins: [jsonEnTiempoDeEjecucion],
  // Dependencias CommonJS que usan require() de módulos de Node.
  banner: {
    js: "import { createRequire as __bvCreateRequire } from 'node:module'; const require = __bvCreateRequire(import.meta.url);",
  },
});

await copyRuntimeAssets(result.metafile.inputs, outfile);
