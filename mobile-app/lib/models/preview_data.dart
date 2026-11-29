/// Synthetic presentation data only. No account or call records are created.
const previewCallId = 'c04ec7105a6b4f638c9e2031d7a82b06';

class PreviewContact {
  PreviewContact({
    required this.name,
    required this.callId,
    this.favorite = false,
    this.blocked = false,
    this.tint = 0,
  });
  String name;
  final String callId;
  bool favorite;
  bool blocked;
  final int tint;
}

List<PreviewContact> sampleContacts() => [
  PreviewContact(
    name: 'Maya Chen',
    callId: 'a12b34cd56ef7890a12b34cd56ef7890',
    favorite: true,
  ),
  PreviewContact(
    name: 'Oliver James',
    callId: 'b23c45de67fa8901b23c45de67fa8901',
    favorite: true,
    tint: 1,
  ),
  PreviewContact(
    name: 'Sofia Rivera',
    callId: 'c34d56ef78ab9012c34d56ef78ab9012',
    tint: 2,
  ),
  PreviewContact(
    name: 'Arjun Shah',
    callId: 'd45e67fa89bc0123d45e67fa89bc0123',
    tint: 3,
  ),
];

class PreviewRecent {
  const PreviewRecent(
    this.contact,
    this.time,
    this.detail, {
    this.missed = false,
    this.incoming = false,
  });
  final PreviewContact contact;
  final String time;
  final String detail;
  final bool missed;
  final bool incoming;
}

class PreviewPreferences {
  bool notifications = true;
  bool keypadSounds = false;
}
