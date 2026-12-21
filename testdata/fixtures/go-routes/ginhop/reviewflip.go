package ginhop

// A field write in a file with no router call (row RN-stores).
func flipGroups(s *Groups) { s.GrOne, s.GrTwo = s.GrTwo, s.GrOne }
