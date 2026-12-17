package mtproto

// Our own methods, for end-to-end encryption on MLS (2bytes #36).
//
// This file is the reason this module is forked. Everything else could live in
// the server: the iOS and Android API layers are ordinary code and our methods
// sit in files of their own there. But incoming objects are built here, from a
// map this package keeps private, and there is no way in from outside.
//
// The constructor ids are computed the way TL computes them - CRC32 of the
// declaration - so they are stable, reproducible from the text above each type,
// and were checked against every id this module already knows.
//
// Kept in one file on purpose. When this module is updated from upstream, this
// is the only thing to carry across.

import "fmt"

const (
	// mls.publishKeyPackages key_packages:Vector<bytes> last_resort:bytes = mls.PublishResult;
	CRC32_mls_publishKeyPackages = int32(-913436181) // 0xc98e11eb

	// mls.publishResult added:int available:int should_refill:Bool devices:int = mls.PublishResult;
	CRC32_mls_publishResult = int32(-472421573) // 0xe3d76b3b

	// mls.claimKeyPackages user_id:long = mls.KeyPackages;
	CRC32_mls_claimKeyPackages = int32(88879177) // 0x054c3049

	// mls.keyPackages packages:Vector<bytes> = mls.KeyPackages;
	CRC32_mls_keyPackages = int32(-548140819) // 0xdf5408ed

	// mls.sendWelcome user_id:long peer_id:long welcome:bytes = mls.Ok;
	CRC32_mls_sendWelcome = int32(2042714623) // 0x79c159ff

	// mls.ok ok:Bool = mls.Ok;
	CRC32_mls_ok = int32(-1518331278) // 0xa5801a72

	// mls.claimConversation peer_id:long group_id:bytes holds:Vector<bytes> = mls.Conversation;
	CRC32_mls_claimConversation = int32(-187340385) // 0xf4d5699f
	// mls.conversation peer_id:long group_id:bytes = mls.Conversation;
	CRC32_mls_conversation = int32(622211617) // 0x25163221
	// mls.membersOf peer_id:long group_id:bytes = mls.Members;
	CRC32_mls_membersOf = int32(1023161582) // 0x3cfc34ee
	// mls.leaf name:bytes user_id:long alive:Bool = mls.Leaf;
	CRC32_mls_leaf = int32(631366541) // 0x25a1e38d
	// mls.members epoch:long holds:Vector<mls.Leaf> wanting:Vector<long> = mls.Members;
	CRC32_mls_members = int32(2000012518) // 0x7735c4e6
	// mls.getWelcomes = mls.Welcomes;
	CRC32_mls_getWelcomes = int32(-512239425) // 0xe177d8bf

	// mls.welcomes welcomes:Vector<mls.Welcome> = mls.Welcomes;
	CRC32_mls_welcomes = int32(-1921518262) // 0x8d77f54a

	// mls.welcome id:long from_id:long welcome:bytes = mls.Welcome;
	CRC32_mls_welcome = int32(215890102) // 0x0cde38b6

	// mls.confirmWelcomes ids:Vector<long> = mls.Ok;
	CRC32_mls_confirmWelcomes = int32(-1226029994) // 0xb6ec4456

	// mls.setRecoverySecret secret:string = mls.Ok;
	CRC32_mls_setRecoverySecret = int32(-369099376) // 0xe9fffd90

	// mls.sendCommit group_id:bytes epoch:long members:Vector<long> commit:bytes holds:Vector<bytes> = mls.CommitResult;
	CRC32_mls_sendCommit = int32(781607113) // 0x2e9660c9

	// mls.commitResult accepted:Bool epoch:long = mls.CommitResult;
	CRC32_mls_commitResult = int32(191372459) // 0x0b681cab

	// mls.getCommits = mls.Commits;
	CRC32_mls_getCommits = int32(1356576713) // 0x50dbb7c9

	// mls.commits commits:Vector<mls.Commit> = mls.Commits;
	CRC32_mls_commits = int32(-902742102) // 0xca313faa

	// mls.commit id:long from_id:long group_id:bytes epoch:long commit:bytes = mls.Commit;
	CRC32_mls_commit = int32(-130530128) // 0xf83844b0

	// mls.confirmCommits ids:Vector<long> = mls.Ok;
	CRC32_mls_confirmCommits = int32(96655983) // 0x05c2da6f

	// Key transparency (#44).
	// mls.getKeyLog user_id:long known_size:long = mls.KeyLog;
	CRC32_mls_getKeyLog = int32(1641178120) // 0x61d26408
	// mls.keyLogHead size:long root:bytes date:int log_key:bytes signature:bytes = mls.KeyLogHead;
	CRC32_mls_keyLogHead = int32(1654801443) // 0x62a24423
	// mls.keyLogEntry index:long name:bytes signature_key:bytes proof:Vector<bytes> = mls.KeyLogEntry;
	CRC32_mls_keyLogEntry = int32(1287681784) // 0x4cc076f8
	// mls.keyLog head:mls.KeyLogHead entries:Vector<mls.KeyLogEntry> consistency:Vector<bytes> = mls.KeyLog;
	CRC32_mls_keyLog = int32(1042434330) // 0x3e22491a
)

// A welcome is what lets a device into a conversation somebody started with it.
// It travels through its own methods rather than as a message, so that no
// client has to hide anything from a chat list.

func (m *TLMlsSendWelcome) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_sendWelcome)
	x.Long(m.UserId)
	// Which chat it is for, so the device joining does not have to guess from
	// who sent it - guessing filed a group as the conversation with whoever
	// invited them (#115).
	x.Long(m.PeerId)
	x.StringBytes(m.Welcome)
	return nil
}

func (m *TLMlsSendWelcome) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.UserId = dBuf.Long()
	m.PeerId = dBuf.Long()
	m.Welcome = dBuf.StringBytes()
	return dBuf.err
}

// What a phone hands over in place of its recovery phrase: a derivation of the
// words, which is enough to recognise somebody typing them and nothing else.
func (m *TLMlsSetRecoverySecret) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_setRecoverySecret)
	x.String(m.Secret)
	return nil
}

func (m *TLMlsSetRecoverySecret) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Secret = dBuf.String()
	return dBuf.err
}

func (m *Mls_Ok) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_ok)
	if m.Ok {
		x.Int(int32(-1720552011)) // boolTrue
	} else {
		x.Int(int32(-1132882121)) // boolFalse
	}
	return nil
}

func (m *Mls_Ok) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Ok = dBuf.Int() == int32(-1720552011)
	return dBuf.err
}

func (m *TLMlsGetWelcomes) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_getWelcomes)
	return nil
}

func (m *TLMlsGetWelcomes) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	return dBuf.err
}

func (m *Mls_Welcome) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_welcome)
	x.Long(m.Id)
	x.Long(m.FromId)
	x.Long(m.PeerId)
	x.StringBytes(m.Welcome)
	return nil
}

func (m *Mls_Welcome) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Id = dBuf.Long()
	m.FromId = dBuf.Long()
	m.PeerId = dBuf.Long()
	m.Welcome = dBuf.StringBytes()
	return dBuf.err
}

func (m *Mls_Welcomes) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_welcomes)
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Welcomes)))
	for _, w := range m.Welcomes {
		if err := w.Encode(x, layer); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mls_Welcomes) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.welcomes: expected a vector, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		return fmt.Errorf("mls.welcomes: %d welcomes is not a number of welcomes", count)
	}
	if !dBuf.charge(int(count) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Welcomes = make([]*Mls_Welcome, 0, count)
	for i := int32(0); i < count; i++ {
		if id := dBuf.Int(); id != CRC32_mls_welcome {
			return fmt.Errorf("mls.welcomes: expected a welcome, got %d", id)
		}
		w := &Mls_Welcome{}
		if err := w.Decode(dBuf); err != nil {
			return err
		}
		m.Welcomes = append(m.Welcomes, w)
	}
	return dBuf.err
}

func (m *TLMlsClaimConversation) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_claimConversation)
	x.Long(m.PeerId)
	x.StringBytes(m.GroupId)
	encodeHolds(x, m.Holds)
	return nil
}

func (m *TLMlsClaimConversation) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.PeerId = dBuf.Long()
	m.GroupId = dBuf.StringBytes()
	holds, err := decodeHolds(dBuf, "mls.claimConversation")
	if err != nil {
		return err
	}
	m.Holds = holds
	return dBuf.err
}

// The roster: who holds a leaf in this group, one entry per leaf, each the
// leaf's identity as MLS carries it - the bytes of <user_id>/<device_id>.
//
// Written once and used by both methods that carry it, because two copies of a
// wire format is how the two come to disagree - and a disagreement here is a
// request the server cannot parse at all.
func encodeHolds(x *EncodeBuf, holds [][]byte) {
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(holds)))
	for _, leaf := range holds {
		x.StringBytes(leaf)
	}
}

func decodeHolds(dBuf *DecodeBuf, method string) ([][]byte, error) {
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return nil, fmt.Errorf("%s: expected a vector of leaves, got %d", method, v)
	}
	count := dBuf.Int()
	// The same bound the members list has. A group larger than this is not a
	// group, and a length taken from the wire has to be refused rather than
	// allocated.
	if count < 0 || count > 1000 {
		return nil, fmt.Errorf("%s: %d is not a number of leaves", method, count)
	}
	if !dBuf.charge(int(count) * 24) { // ice9: a decoder's backing array charges the heap budget (#340)
		return nil, dBuf.GetError()
	}
	holds := make([][]byte, 0, count)
	for i := int32(0); i < count; i++ {
		holds = append(holds, dBuf.StringBytes())
	}
	return holds, nil
}

func (m *Mls_Conversation) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_conversation)
	x.Long(m.PeerId)
	x.StringBytes(m.GroupId)
	return nil
}

func (m *Mls_Conversation) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.PeerId = dBuf.Long()
	m.GroupId = dBuf.StringBytes()
	return dBuf.err
}

func (m *TLMlsMembersOf) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_membersOf)
	x.Long(m.PeerId)
	x.StringBytes(m.GroupId)
	return nil
}

func (m *TLMlsMembersOf) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.PeerId = dBuf.Long()
	m.GroupId = dBuf.StringBytes()
	return dBuf.err
}

func (m *Mls_Leaf) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_leaf)
	x.StringBytes(m.Name)
	x.Long(m.UserId)
	if m.Alive {
		x.Int(int32(-1720552011)) // boolTrue, 0x997275b5
	} else {
		x.Int(int32(-1132882121)) // boolFalse, 0xbc799737
	}
	return nil
}

func (m *Mls_Leaf) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Name = dBuf.StringBytes()
	m.UserId = dBuf.Long()
	m.Alive = dBuf.Int() == int32(-1720552011)
	return dBuf.err
}

func (m *Mls_Members) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_members)
	x.Long(m.Epoch)
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Holds)))
	for _, leaf := range m.Holds {
		if err := leaf.Encode(x, layer); err != nil {
			return err
		}
	}
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Wanting)))
	for _, who := range m.Wanting {
		x.Long(who)
	}
	return nil
}

func (m *Mls_Members) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Epoch = dBuf.Long()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.members: expected a vector of leaves, got %d", v)
	}
	held := dBuf.Int()
	if held < 0 || held > 1000 {
		return fmt.Errorf("mls.members: %d is not a number of leaves", held)
	}
	if !dBuf.charge(int(held) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Holds = make([]*Mls_Leaf, 0, held)
	for i := int32(0); i < held; i++ {
		if v := dBuf.Int(); v != CRC32_mls_leaf {
			return fmt.Errorf("mls.members: expected a leaf, got %d", v)
		}
		leaf := &Mls_Leaf{}
		if err := leaf.Decode(dBuf); err != nil {
			return err
		}
		m.Holds = append(m.Holds, leaf)
	}
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.members: expected a vector of people, got %d", v)
	}
	wanted := dBuf.Int()
	if wanted < 0 || wanted > 1000 {
		return fmt.Errorf("mls.members: %d is not a number of people", wanted)
	}
	if !dBuf.charge(int(wanted) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Wanting = make([]int64, 0, wanted)
	for i := int32(0); i < wanted; i++ {
		m.Wanting = append(m.Wanting, dBuf.Long())
	}
	return dBuf.err
}

func (m *TLMlsConfirmWelcomes) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_confirmWelcomes)
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Ids)))
	for _, id := range m.Ids {
		x.Long(id)
	}
	return nil
}

func (m *TLMlsConfirmWelcomes) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.confirmWelcomes: expected a vector, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		return fmt.Errorf("mls.confirmWelcomes: %d ids is not a number of ids", count)
	}
	if !dBuf.charge(int(count) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Ids = make([]int64, 0, count)
	for i := int32(0); i < count; i++ {
		m.Ids = append(m.Ids, dBuf.Long())
	}
	return dBuf.err
}

func (m *TLMlsPublishKeyPackages) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_publishKeyPackages)
	x.Int(int32(0x1cb5c415)) // vector
	x.Int(int32(len(m.KeyPackages)))
	for _, p := range m.KeyPackages {
		x.StringBytes(p)
	}
	x.StringBytes(m.LastResort)
	x.StringBytes(m.Name)
	return nil
}

func (m *TLMlsPublishKeyPackages) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.publishKeyPackages: expected a vector, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		// A length is attacker-controlled until it has been looked at.
		return fmt.Errorf("mls.publishKeyPackages: %d key packages is not a number of key packages", count)
	}
	if !dBuf.charge(int(count) * 24) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.KeyPackages = make([][]byte, 0, count)
	for i := int32(0); i < count; i++ {
		m.KeyPackages = append(m.KeyPackages, dBuf.StringBytes())
	}
	m.LastResort = dBuf.StringBytes()
	m.Name = dBuf.StringBytes()
	return dBuf.err
}

func (m *Mls_PublishResult) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_publishResult)
	x.Int(m.Added)
	x.Int(m.Available)
	if m.ShouldRefill {
		x.Int(int32(-1720552011)) // boolTrue, 0x997275b5
	} else {
		x.Int(int32(-1132882121)) // boolFalse, 0xbc799737
	}
	// How many devices of this account have published anything. It is what tells
	// a phone that another phone of the same person has signed in since the
	// conversation started - the comparison of members is about people and
	// cannot see it (#41).
	x.Int(m.Devices)
	return nil
}

func (m *Mls_PublishResult) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Added = dBuf.Int()
	m.Available = dBuf.Int()
	m.ShouldRefill = dBuf.Int() == int32(-1720552011)
	m.Devices = dBuf.Int()
	return dBuf.err
}

func (m *TLMlsClaimKeyPackages) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_claimKeyPackages)
	x.Long(m.UserId)
	return nil
}

func (m *TLMlsClaimKeyPackages) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.UserId = dBuf.Long()
	return dBuf.err
}

func (m *Mls_KeyPackages) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_keyPackages)
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Packages)))
	for _, p := range m.Packages {
		x.StringBytes(p)
	}
	return nil
}

func (m *Mls_KeyPackages) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.keyPackages: expected a vector, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		return fmt.Errorf("mls.keyPackages: %d packages is not a number of packages", count)
	}
	if !dBuf.charge(int(count) * 24) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Packages = make([][]byte, 0, count)
	for i := int32(0); i < count; i++ {
		m.Packages = append(m.Packages, dBuf.StringBytes())
	}
	return dBuf.err
}

func (m *TLMlsGetKeyLog) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_getKeyLog)
	x.Long(m.UserId)
	x.Long(m.KnownSize)
	return nil
}

func (m *TLMlsGetKeyLog) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.UserId = dBuf.Long()
	m.KnownSize = dBuf.Long()
	return dBuf.err
}

func (m *Mls_KeyLogHead) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_keyLogHead)
	x.Long(m.Size)
	x.StringBytes(m.Root)
	x.Int(m.Date)
	x.StringBytes(m.LogKey)
	x.StringBytes(m.Signature)
	return nil
}

func (m *Mls_KeyLogHead) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Size = dBuf.Long()
	m.Root = dBuf.StringBytes()
	m.Date = dBuf.Int()
	m.LogKey = dBuf.StringBytes()
	m.Signature = dBuf.StringBytes()
	return dBuf.err
}

// A proof is at most one hash per level of the tree; 64 levels hold any log.
func encodeHashes(x *EncodeBuf, hashes [][]byte) {
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(hashes)))
	for _, h := range hashes {
		x.StringBytes(h)
	}
}

func decodeHashes(dBuf *DecodeBuf, what string) ([][]byte, error) {
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return nil, fmt.Errorf("%s: expected a vector of hashes, got %d", what, v)
	}
	count := dBuf.Int()
	if count < 0 || count > 128 {
		return nil, fmt.Errorf("%s: %d is not a number of hashes in a proof", what, count)
	}
	if !dBuf.charge(int(count) * 24) { // ice9: a decoder's backing array charges the heap budget (#340)
		return nil, dBuf.GetError()
	}
	hashes := make([][]byte, 0, count)
	for i := int32(0); i < count; i++ {
		hashes = append(hashes, dBuf.StringBytes())
	}
	return hashes, nil
}

func (m *Mls_KeyLogEntry) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_keyLogEntry)
	x.Long(m.Index)
	x.StringBytes(m.Name)
	x.StringBytes(m.SignatureKey)
	encodeHashes(x, m.Proof)
	return nil
}

func (m *Mls_KeyLogEntry) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Index = dBuf.Long()
	m.Name = dBuf.StringBytes()
	m.SignatureKey = dBuf.StringBytes()
	proof, err := decodeHashes(dBuf, "mls.keyLogEntry")
	if err != nil {
		return err
	}
	m.Proof = proof
	return dBuf.err
}

func (m *Mls_KeyLog) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_keyLog)
	head := m.Head
	if head == nil {
		head = &Mls_KeyLogHead{}
	}
	if err := head.Encode(x, layer); err != nil {
		return err
	}
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Entries)))
	for _, e := range m.Entries {
		if err := e.Encode(x, layer); err != nil {
			return err
		}
	}
	encodeHashes(x, m.Consistency)
	return nil
}

func (m *Mls_KeyLog) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	if v := dBuf.Int(); v != CRC32_mls_keyLogHead {
		return fmt.Errorf("mls.keyLog: expected a head, got %d", v)
	}
	m.Head = &Mls_KeyLogHead{}
	if err := m.Head.Decode(dBuf); err != nil {
		return err
	}
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.keyLog: expected a vector of entries, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		return fmt.Errorf("mls.keyLog: %d is not a number of entries", count)
	}
	if !dBuf.charge(int(count) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Entries = make([]*Mls_KeyLogEntry, 0, count)
	for i := int32(0); i < count; i++ {
		if v := dBuf.Int(); v != CRC32_mls_keyLogEntry {
			return fmt.Errorf("mls.keyLog: expected an entry, got %d", v)
		}
		e := &Mls_KeyLogEntry{}
		if err := e.Decode(dBuf); err != nil {
			return err
		}
		m.Entries = append(m.Entries, e)
	}
	consistency, err := decodeHashes(dBuf, "mls.keyLog")
	if err != nil {
		return err
	}
	m.Consistency = consistency
	return dBuf.err
}

// Registered here rather than in the generated table, so that regenerating that
// table from upstream cannot silently drop them.
// A commit moves a conversation to its next epoch. It travels through its own
// methods for the same reason a welcome does: handshake traffic never touches
// the message pipeline, so no client has to hide it from a chat list.

func (m *TLMlsSendCommit) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_sendCommit)
	x.StringBytes(m.GroupId)
	x.Long(m.Epoch)
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Members)))
	for _, id := range m.Members {
		x.Long(id)
	}
	x.StringBytes(m.Commit)
	encodeHolds(x, m.Holds)
	return nil
}

func (m *TLMlsSendCommit) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.GroupId = dBuf.StringBytes()
	m.Epoch = dBuf.Long()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.sendCommit: expected a vector, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		return fmt.Errorf("mls.sendCommit: %d members is not a number of members", count)
	}
	if !dBuf.charge(int(count) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Members = make([]int64, 0, count)
	for i := int32(0); i < count; i++ {
		m.Members = append(m.Members, dBuf.Long())
	}
	m.Commit = dBuf.StringBytes()
	holds, err := decodeHolds(dBuf, "mls.sendCommit")
	if err != nil {
		return err
	}
	m.Holds = holds
	return dBuf.err
}

func (m *Mls_CommitResult) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_commitResult)
	if m.Accepted {
		x.Int(int32(-1720552011)) // boolTrue
	} else {
		x.Int(int32(-1132882121)) // boolFalse
	}
	x.Long(m.Epoch)
	return nil
}

func (m *Mls_CommitResult) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Accepted = dBuf.Int() == int32(-1720552011)
	m.Epoch = dBuf.Long()
	return dBuf.err
}

func (m *TLMlsGetCommits) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_getCommits)
	return nil
}

func (m *TLMlsGetCommits) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	return dBuf.err
}

func (m *Mls_Commit) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_commit)
	x.Long(m.Id)
	x.Long(m.FromId)
	x.StringBytes(m.GroupId)
	x.Long(m.Epoch)
	x.StringBytes(m.Commit)
	return nil
}

func (m *Mls_Commit) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	m.Id = dBuf.Long()
	m.FromId = dBuf.Long()
	m.GroupId = dBuf.StringBytes()
	m.Epoch = dBuf.Long()
	m.Commit = dBuf.StringBytes()
	return dBuf.err
}

func (m *Mls_Commits) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_commits)
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Commits)))
	for _, c := range m.Commits {
		if err := c.Encode(x, layer); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mls_Commits) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.commits: expected a vector, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		return fmt.Errorf("mls.commits: %d commits is not a number of commits", count)
	}
	if !dBuf.charge(int(count) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Commits = make([]*Mls_Commit, 0, count)
	for i := int32(0); i < count; i++ {
		if id := dBuf.Int(); id != CRC32_mls_commit {
			return fmt.Errorf("mls.commits: expected a commit, got %d", id)
		}
		c := &Mls_Commit{}
		if err := c.Decode(dBuf); err != nil {
			return err
		}
		m.Commits = append(m.Commits, c)
	}
	return dBuf.err
}

func (m *TLMlsConfirmCommits) Encode(x *EncodeBuf, layer int32) error {
	x.Int(CRC32_mls_confirmCommits)
	x.Int(int32(0x1cb5c415))
	x.Int(int32(len(m.Ids)))
	for _, id := range m.Ids {
		x.Long(id)
	}
	return nil
}

func (m *TLMlsConfirmCommits) Decode(dBuf *DecodeBuf) error {
	if !dBuf.enter() {
		return dBuf.GetError()
	}
	defer dBuf.leave()
	if v := dBuf.Int(); v != int32(0x1cb5c415) {
		return fmt.Errorf("mls.confirmCommits: expected a vector, got %d", v)
	}
	count := dBuf.Int()
	if count < 0 || count > 1000 {
		return fmt.Errorf("mls.confirmCommits: %d ids is not a number of ids", count)
	}
	if !dBuf.charge(int(count) * 8) { // ice9: a decoder's backing array charges the heap budget (#340)
		return dBuf.GetError()
	}
	m.Ids = make([]int64, 0, count)
	for i := int32(0); i < count; i++ {
		m.Ids = append(m.Ids, dBuf.Long())
	}
	return dBuf.err
}

func init() {
	clazzIdRegisters2[CRC32_mls_publishKeyPackages] = func() TLObject { return &TLMlsPublishKeyPackages{} }
	clazzIdRegisters2[CRC32_mls_publishResult] = func() TLObject { return &Mls_PublishResult{} }
	clazzIdRegisters2[CRC32_mls_claimKeyPackages] = func() TLObject { return &TLMlsClaimKeyPackages{} }
	clazzIdRegisters2[CRC32_mls_keyPackages] = func() TLObject { return &Mls_KeyPackages{} }
	clazzIdRegisters2[CRC32_mls_sendWelcome] = func() TLObject { return &TLMlsSendWelcome{} }
	clazzIdRegisters2[CRC32_mls_setRecoverySecret] = func() TLObject { return &TLMlsSetRecoverySecret{} }
	clazzIdRegisters2[CRC32_mls_ok] = func() TLObject { return &Mls_Ok{} }
	clazzIdRegisters2[CRC32_mls_claimConversation] = func() TLObject { return &TLMlsClaimConversation{} }
	clazzIdRegisters2[CRC32_mls_conversation] = func() TLObject { return &Mls_Conversation{} }
	clazzIdRegisters2[CRC32_mls_membersOf] = func() TLObject { return &TLMlsMembersOf{} }
	clazzIdRegisters2[CRC32_mls_leaf] = func() TLObject { return &Mls_Leaf{} }
	clazzIdRegisters2[CRC32_mls_members] = func() TLObject { return &Mls_Members{} }
	clazzIdRegisters2[CRC32_mls_getWelcomes] = func() TLObject { return &TLMlsGetWelcomes{} }
	clazzIdRegisters2[CRC32_mls_welcomes] = func() TLObject { return &Mls_Welcomes{} }
	clazzIdRegisters2[CRC32_mls_welcome] = func() TLObject { return &Mls_Welcome{} }
	clazzIdRegisters2[CRC32_mls_confirmWelcomes] = func() TLObject { return &TLMlsConfirmWelcomes{} }
	clazzIdRegisters2[CRC32_mls_sendCommit] = func() TLObject { return &TLMlsSendCommit{} }
	clazzIdRegisters2[CRC32_mls_commitResult] = func() TLObject { return &Mls_CommitResult{} }
	clazzIdRegisters2[CRC32_mls_getCommits] = func() TLObject { return &TLMlsGetCommits{} }
	clazzIdRegisters2[CRC32_mls_commits] = func() TLObject { return &Mls_Commits{} }
	clazzIdRegisters2[CRC32_mls_commit] = func() TLObject { return &Mls_Commit{} }
	clazzIdRegisters2[CRC32_mls_confirmCommits] = func() TLObject { return &TLMlsConfirmCommits{} }
	clazzIdRegisters2[CRC32_mls_getKeyLog] = func() TLObject { return &TLMlsGetKeyLog{} }
	clazzIdRegisters2[CRC32_mls_keyLogHead] = func() TLObject { return &Mls_KeyLogHead{} }
	clazzIdRegisters2[CRC32_mls_keyLogEntry] = func() TLObject { return &Mls_KeyLogEntry{} }
	clazzIdRegisters2[CRC32_mls_keyLog] = func() TLObject { return &Mls_KeyLog{} }

	// And where each request goes. Without this the proxy has nowhere to send
	// them and answers "not found method", which names the symptom and not the
	// missing line.
	rpcContextRegisters["TLMlsPublishKeyPackages"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_publishKeyPackages",
		func() interface{} { return new(Mls_PublishResult) },
	}
	rpcContextRegisters["TLMlsClaimKeyPackages"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_claimKeyPackages",
		func() interface{} { return new(Mls_KeyPackages) },
	}
	rpcContextRegisters["TLMlsSendWelcome"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_sendWelcome",
		func() interface{} { return new(Mls_Ok) },
	}
	rpcContextRegisters["TLMlsClaimConversation"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_claimConversation",
		func() interface{} { return new(Mls_Conversation) },
	}
	rpcContextRegisters["TLMlsMembersOf"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_membersOf",
		func() interface{} { return new(Mls_Members) },
	}
	rpcContextRegisters["TLMlsGetWelcomes"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_getWelcomes",
		func() interface{} { return new(Mls_Welcomes) },
	}
	rpcContextRegisters["TLMlsSendCommit"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_sendCommit",
		func() interface{} { return new(Mls_CommitResult) },
	}
	rpcContextRegisters["TLMlsGetCommits"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_getCommits",
		func() interface{} { return new(Mls_Commits) },
	}
	rpcContextRegisters["TLMlsConfirmCommits"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_confirmCommits",
		func() interface{} { return new(Mls_Ok) },
	}
	rpcContextRegisters["TLMlsConfirmWelcomes"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_confirmWelcomes",
		func() interface{} { return new(Mls_Ok) },
	}
	rpcContextRegisters["TLMlsSetRecoverySecret"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_setRecoverySecret",
		func() interface{} { return new(Mls_Ok) },
	}
	rpcContextRegisters["TLMlsGetKeyLog"] = RPCContextTuple{
		"/mtproto.RPCMls/mls_getKeyLog",
		func() interface{} { return new(Mls_KeyLog) },
	}
}

// MlsConstructorNames is what the log and the tests use to name our methods,
// since they are not in the generated tables that name everything else.
func MlsConstructorNames() map[int32]string {
	return map[int32]string{
		CRC32_mls_publishKeyPackages: "mls.publishKeyPackages",
		CRC32_mls_publishResult:      "mls.publishResult",
		CRC32_mls_claimKeyPackages:   "mls.claimKeyPackages",
		CRC32_mls_keyPackages:        "mls.keyPackages",
		CRC32_mls_sendWelcome:        "mls.sendWelcome",
		CRC32_mls_ok:                 "mls.ok",
		CRC32_mls_getWelcomes:        "mls.getWelcomes",
		CRC32_mls_welcomes:           "mls.welcomes",
		CRC32_mls_welcome:            "mls.welcome",
		CRC32_mls_confirmWelcomes:    "mls.confirmWelcomes",
		CRC32_mls_setRecoverySecret:  "mls.setRecoverySecret",
		CRC32_mls_sendCommit:         "mls.sendCommit",
		CRC32_mls_commitResult:       "mls.commitResult",
		CRC32_mls_getCommits:         "mls.getCommits",
		CRC32_mls_commits:            "mls.commits",
		CRC32_mls_commit:             "mls.commit",
		CRC32_mls_confirmCommits:     "mls.confirmCommits",
		CRC32_mls_claimConversation:  "mls.claimConversation",
		CRC32_mls_conversation:       "mls.conversation",
		CRC32_mls_membersOf:          "mls.membersOf",
		CRC32_mls_leaf:               "mls.leaf",
		CRC32_mls_members:            "mls.members",
		CRC32_mls_getKeyLog:          "mls.getKeyLog",
		CRC32_mls_keyLogHead:         "mls.keyLogHead",
		CRC32_mls_keyLogEntry:        "mls.keyLogEntry",
		CRC32_mls_keyLog:             "mls.keyLog",
		CRC32_updateMlsMailbox:       "updateMlsMailbox",
	}
}
