// Exercise the same extractor and external JSON writer that the pinned action runs.
const path = require("node:path")
const [action, name, outputFilePath, externalDataJsonPath] = process.argv.slice(2)
const { extractResult } = require(path.join(action, "dist/src/extract.js"))
const { writeBenchmark } = require(path.join(action, "dist/src/write.js"))
const config = { tool: "go", name, outputFilePath, externalDataJsonPath, saveDataFile: true, maxItemsInChart: 20 }
extractResult(config).then(result => writeBenchmark(result, config)).catch(error => {
  console.error(error)
  process.exitCode = 1
})
