{
  description = "A development shell with the adp that this repository's ADP skills need";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
    in
    {
      devShells = nixpkgs.lib.genAttrs systems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShell {
            packages = [ pkgs.gh ];
            # Keeps the adp that the committed skills need in .tools/bin,
            # which git ignores, and puts it first on PATH.
            shellHook = ''
              root=$(git rev-parse --show-toplevel)
              export PATH="$root/.tools/bin:$PATH"
              "$root/.adp/install.sh" --dir "$root/.tools/bin"
            '';
          };
        }
      );
    };
}
