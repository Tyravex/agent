"""Compatibility entrypoint for BeamMP tests and the embedded application relay."""
def supervise_beammp(binary, arguments, input_stream=None):
    relay = globals().get('supervise_application')
    if relay is None:
        from nativeruntime.stdin_supervisor import supervise_application as relay
    return relay(binary, arguments, input_stream)
