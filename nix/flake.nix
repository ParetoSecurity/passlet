{
  description = "Passlet development dependencies";
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    home-manager = {
      url = "github:nix-community/home-manager/release-26.11";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    devenv.url = "github:cachix/devenv";
  };
  outputs = { nixpkgs, devenv, home-manager, ... }: {
    lib.packagingTest = { source, system }: import ./packaging-test.nix {
      pkgs = import nixpkgs { inherit system; };
      inherit home-manager source;
    };
    lib.sources = { inherit nixpkgs devenv; };
    lib.integrationTest = { source, system, agentArchive ? null }:
      import ./integration.nix { pkgs = import nixpkgs { inherit system; }; inherit source agentArchive; };
  };
}
