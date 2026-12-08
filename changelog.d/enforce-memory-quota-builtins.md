### Security

- Enforce `Limits.Memory` inside high-allocation JS built-ins on native sandboxes so exceeding the budget stops the VM immediately with an uncatchable `ERR_NSH_QUOTA_EXCEEDED` (#35 by @oneo-me).
