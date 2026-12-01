// Package netguard checks destination addresses before connecting to URLs
// supplied by callers. [Transport] builds a direct HTTP transport with
// [Control] installed on its dialer. The dialer checks each socket's address
// candidate after DNS resolution and before connecting, including for redirects.
// Keep-alive requests reuse sockets checked when they were opened.
//
// [Check] classifies an address. [CheckHost] checks every record in a lookup
// and can be used for pre-flight feedback alongside Control. To enforce
// whole-host refusal at dial time, use CheckHost inside a custom dial
// function and dial exactly the returned addresses. Control checks each
// candidate separately, so a mixed answer can connect through an allowed
// address. Refusals match [ErrBlocked] and carry a [BlockedError] reason.
//
// The policy covers address classes. Deployments with additional routing
// rules can compose a local check after Control, as in ExampleControl.
// IPv6 addresses must be in 2000::/3 after the ordinary address checks.
// In particular, the well-known DNS64 prefix 64:ff9b::/96 is refused.
// On an IPv6-only network using this DNS64 prefix, allow it in both
// CheckHost and Control only after checking the embedded IPv4 address.
// A network-specific translation prefix can be inside 2000::/3 and needs
// its own check. The policy also refuses the entire 2001::/23 block,
// including reachable infrastructure such as AS112 and ORCHIDv2.
//
// Callers own URL schemes and redirect policy. Setting Proxy on a guarded
// transport checks the proxy address and leaves the target unchecked.
// Replacing DialContext or setting DialTLSContext or DialTLS can bypass the
// guard.
package netguard
