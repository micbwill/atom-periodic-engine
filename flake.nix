{
  description = "Epistemic Open Atom — Periodic Microkernel, Linux io_uring Storage & Assistive Fabric";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = import nixpkgs { inherit system; };
    in {
      # 1. Reproducible Polyglot Dev Environment (`nix develop`)
      devShells.${system}.default = pkgs.mkShell {
        buildInputs = with pkgs; [
          go
          gcc
          gnumake
          linuxHeaders
          cargo
          rustc
          zig
          sqlite
          python3
          caddy
        ];
        shellHook = ''
          export CGO_ENABLED=1
          echo "=== Epistemic Foundry Polyglot Nix Shell Ready (C11 / Go / Rust / Zig) ==="
        '';
      };

      # 2. Declarative Edge & Wizard Binary Package (`nix build .#default`)
      packages.${system}.default = pkgs.buildGoModule {
        pname = "epistemic-atom";
        version = "13.0.0";
        src = ./.;
        vendorHash = null;
        nativeBuildInputs = [ pkgs.gcc pkgs.linuxHeaders ];
        env.CGO_ENABLED = "1";
        subPackages = [ "cmd/wizard" "cmd/e2e" "cmd/saas" "cmd/live" ];
      };
    };
}
