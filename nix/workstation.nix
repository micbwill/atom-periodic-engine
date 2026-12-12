# Declarative NixOS System Module for Epistemic Foundry Appliances
# Configures: Canadian locale (en_CA), kernel HugePages for C11 Atom rings,
# Orca screen-reader accessibility, and automatic Epistemic Wizard boot.
{ config, pkgs, lib, ... }:

{
  options.services.epistemicAtom = {
    enable = lib.mkEnableOption "Epistemic Open Atom Microkernel & Assistive Fabric";
    mode = lib.mkOption {
      type = lib.types.enum [ "personal-os" "factory-edge" "sovereign-cloud" ];
      default = "factory-edge";
      description = "Active Periodic Domain Molecule preset for this node.";
    };
    hugePages2MB = lib.mkOption {
      type = lib.types.int;
      default = 256; # 512 MB pinned 2MB HugePages for zero-TLB-miss Atom rings
      description = "Number of 2MB kernel HugePages reserved at boot.";
    };
  };

  config = lib.mkIf config.services.epistemicAtom.enable {
    # 1. Canadian Sovereign Jurisdiction & Locale
    time.timeZone = lib.mkDefault "America/Vancouver";
    i18n.defaultLocale = lib.mkDefault "en_CA.UTF-8";

    # 2. Silicon & Kernel Tuning (2MB HugePages + Deep Socket Buffers for sendmmsg/recvmmsg)
    boot.kernel.sysctl = {
      "vm.nr_hugepages" = config.services.epistemicAtom.hugePages2MB;
      "net.core.rmem_max" = 16777216;
      "net.core.wmem_max" = 16777216;
    };

    # 3. Native OS-Level Screen Reader & Assistive Accessibility Stack
    services.gnome.at-spi2-core.enable = true;
    programs.orca.enable = true;
    sound.enable = true;

    # 4. Dedicated Epistemic Runtime User & NVMe Storage Directory
    users.users.epistemic = {
      isSystemUser = true;
      group = "epistemic";
      home = "/var/lib/epistemic";
      createHome = true;
    };
    users.groups.epistemic = {};

    # 5. Hardened Systemd Service for Epistemic Atom Runtime
    systemd.services.epistemic-atom = {
      description = "Epistemic Open Atom Microkernel (${config.services.epistemicAtom.mode})";
      after = [ "network.target" ];
      wantedBy = [ "multi-user.target" ];
      serviceConfig = {
        User = "epistemic";
        Group = "epistemic";
        WorkingDirectory = "/var/lib/epistemic";
        ExecStart = if config.services.epistemicAtom.mode == "sovereign-cloud"
                    then "${pkgs.epistemic-atom}/bin/saas"
                    else "${pkgs.epistemic-atom}/bin/live";
        Restart = "always";
        RestartSec = "1s";
        LimitMEMLOCK = "infinity";
      };
    };
  };
}
