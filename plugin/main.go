package main

import (
	"os"

	filecoin "github.com/SgtPooki/plakar-filecoin"
	sdk "github.com/PlakarKorp/go-kloset-sdk"
)

func main() {
	sdk.EntrypointStorage(os.Args, filecoin.NewStore)
}
